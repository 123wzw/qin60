package game

import (
	"context"
	"sync"
	"time"

	"amongus-server/internal/config"
	"amongus-server/pkg/anticheat"
	"amongus-server/pkg/match"
	"amongus-server/pkg/network"
	"amongus-server/pkg/protocol"
	"amongus-server/pkg/room"
	"amongus-server/pkg/skill"
	"amongus-server/pkg/spectate"
)

type GameLoop struct {
	rooms         *room.RoomManager
	network       *network.Server
	ticker        *time.Ticker
	frameRate     int
	frameInterval time.Duration
	running       bool
	mu            sync.Mutex
	ctx           context.Context
	cancel        context.CancelFunc
	anticheat     *anticheat.AntiCheat
	matcher       *match.MatchmakingQueue
	wg            sync.WaitGroup
	lagComp       *network.ServerLagCompensation
	spectateCast  *spectate.Broadcaster
	skillTable    *skill.SkillConfigTable
	specDelayMs   uint64
}

func NewGameLoop(rm *room.RoomManager, net *network.Server, frameRate int, ac config.AntiCheatCfg, skillTable *skill.SkillConfigTable, specDelayMs uint64) *GameLoop {
	if frameRate <= 0 {
		frameRate = 20
	}
	if skillTable == nil {
		skillTable = skill.DefaultConfigTable()
	}
	if specDelayMs == 0 {
		specDelayMs = 10000
	}
	s := &GameLoop{
		rooms:         rm,
		network:       net,
		frameRate:     frameRate,
		frameInterval: time.Second / time.Duration(frameRate),
		lagComp:       network.NewServerLagCompensation(120),
		skillTable:    skillTable,
		specDelayMs:   specDelayMs,
	}
	s.spectateCast = spectate.NewBroadcaster(net, specDelayMs, 10)
	acCfg := anticheat.AntiCheatConfig{
		SpeedThreshold:  ac.SpeedThreshold,
		TaskMinTime:     ac.TaskMinTime,
		KillMaxRange:    ac.KillMaxRange,
		VisionMaxRange:  ac.VisionMaxRange,
		ReportThreshold: ac.ReportThreshold,
	}
	s.anticheat = anticheat.NewAntiCheat(acCfg)
	s.matcher = match.NewMatchmakingQueue()
	net.SetOnMessage(s.processMessage)
	return s
}

func (s *GameLoop) Start() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running {
		return
	}
	s.running = true
	s.ticker = time.NewTicker(s.frameInterval)
	s.ctx, s.cancel = context.WithCancel(context.Background())
	s.spectateCast.Start()
	go s.tickLoop()
	go s.matchLoop()
}

func (s *GameLoop) Stop() {
	s.mu.Lock()
	s.running = false
	s.mu.Unlock()
	s.cancel()
	s.spectateCast.Stop()
	if s.ticker != nil {
		s.ticker.Stop()
	}
	s.wg.Wait()
}

func (s *GameLoop) tickLoop() {
	s.wg.Add(1)
	defer s.wg.Done()
	for {
		select {
		case <-s.ticker.C:
			s.mu.Lock()
			if !s.running {
				s.mu.Unlock()
				return
			}
			s.mu.Unlock()
			s.tick()
		case <-s.ctx.Done():
			return
		}
	}
}

func (s *GameLoop) tick() {
	dt := 1.0 / float64(s.frameRate)
	rooms := s.rooms.GetAllRooms()
	for _, r := range rooms {
		r.Mu.Lock()
		if r.Phase != room.PhasePlaying {
			r.Mu.Unlock()
			continue
		}
		r.FrameNum++
		r.Tick(dt)
		r.PhysicsWorld.Step(dt)
		r.SyncPositions()

		nowMs := uint64(time.Now().UnixMilli())
		for pid, p := range r.Players {
			if p.IsAlive {
				s.anticheat.RecordPlayerState(pid, p.X, p.Y, int64(nowMs))
				rttMs, _ := s.network.GetRTT(pid)
				s.anticheat.RecordPlayerRTT(pid, rttMs)
				vx := 0.0
				vy := 0.0
				if b, ok := r.Bodies[pid]; ok {
					vx = b.Velocity.X
					vy = b.Velocity.Y
				}
				s.lagComp.RecordPlayer(pid, r.FrameNum, nowMs, p.X, p.Y, vx, vy)
			}
		}

		winner, gameOver := r.CheckWinCondition()
		if gameOver {
			r.Winner = winner
			r.Phase = room.PhaseGameOver
			r.Mu.Unlock()
			continue
		}

		players := make([]string, 0, len(r.Players))
		playerX := make(map[string]float64, len(r.Players))
		playerY := make(map[string]float64, len(r.Players))
		playerVel := make(map[string]float64, len(r.Players))
		specPlayers := make([]protocol.PlayerState, 0, len(r.Players))
		for pid, p := range r.Players {
			players = append(players, pid)
			playerX[pid] = p.X
			playerY[pid] = p.Y
			playerVel[pid] = p.Speed
			specPlayers = append(specPlayers, protocol.PlayerState{
				ID:          pid,
				X:           float32(p.X),
				Y:           float32(p.Y),
				Direction:   p.Direction,
				IsAlive:     p.IsAlive,
				Role:        p.Role,
				Speed:       float32(p.Speed),
				SkillID:     p.SkillID,
				IsSpectator: p.IsSpectator,
			})
		}
		specTasks := make([]protocol.TaskState, 0)
		if r.TaskManager != nil {
			active := r.TaskManager.GetActiveTasks()
			for _, t := range active {
				status := uint8(0)
				if t.IsCompleted {
					status = 2
				} else if t.IsValidating {
					status = 1
				}
				cfg := r.TaskManager.GetConfig(t.ConfigID)
				progress := float32(0)
				if cfg != nil && cfg.RequiredProgress > 0 {
					progress = float32(t.Progress) / float32(cfg.RequiredProgress)
				}
				specTasks = append(specTasks, protocol.TaskState{
					TaskID:   t.ConfigID,
					Status:   status,
					Progress: progress,
				})
			}
		}
		frame := r.FrameNum
		roomID := r.ID
		specSab := protocol.SabotageState{
			IsActive:      r.SabotageActive,
			SabotageType:  uint8(r.SabotageType),
			TimeRemaining: 0,
		}
		if r.SabotageActive && r.SabotageEndTime > 0 {
			remaining := float64(r.SabotageEndTime-time.Now().UnixNano()) / float64(time.Second)
			if remaining < 0 {
				remaining = 0
			}
			specSab.TimeRemaining = float32(remaining)
		}
		gamePhase := r.Phase
		r.Mu.Unlock()

		fs := spectate.FrameSnapshot{
			Timestamp:     network.NowMs(),
			FrameNum:      frame,
			Players:       specPlayers,
			Tasks:         specTasks,
			SabotageState: specSab,
			GamePhase:     gamePhase,
		}
		s.spectateCast.PushFrame(roomID, fs)

		serverTS := network.NowMs()
		for _, pid := range players {
			r.Mu.RLock()
			playerSnap := r.GetVisibleSnapshot(pid)
			r.Mu.RUnlock()
			playerSnap.ServerTimestamp = serverTS
			playerSnap.FrameNum = frame
			payloadData, _ := playerSnap.MarshalBinary()
			msg := protocol.NewMessage(protocol.S2CSnapshot, pid, payloadData)
			s.network.Send(pid, msg)
		}
	}
}

func (s *GameLoop) matchLoop() {
	s.wg.Add(1)
	defer s.wg.Done()
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			s.mu.Lock()
			if !s.running {
				s.mu.Unlock()
				return
			}
			s.mu.Unlock()
			result := s.matcher.TryMatch()
			if result != nil {
				maxPlayers := result.Players[0].Preferences.MaxPlayers
				r := s.rooms.CreateRoom(maxPlayers, 2)
				r.MapName = result.Players[0].Preferences.MapName
				for _, p := range result.Players {
					player := &room.Player{
						ID:      p.PlayerID,
						Name:    p.PlayerID,
						IsAlive: true,
						Speed:   room.PlayerSpeed,
						MMR:     p.MMR,
					}
					s.rooms.JoinRoom(r.ID, p.PlayerID, player)
				}
			}
		case <-s.ctx.Done():
			return
		}
	}
}

func (s *GameLoop) processMessage(msg *protocol.Message) {
	switch msg.Type {
	case protocol.C2SJoin:
		s.handleJoin(msg)
	case protocol.C2SLeave:
		s.handleLeave(msg)
	case protocol.C2SInput:
		s.handleInput(msg)
	case protocol.C2STaskAction:
		s.handleTaskAction(msg)
	case protocol.C2SReport:
		s.handleReport(msg)
	case protocol.C2SVote:
		s.handleVote(msg)
	case protocol.C2SKill:
		s.handleKill(msg)
	case protocol.C2SSabotage:
		s.handleSabotage(msg)
	case protocol.C2SReady:
		s.handleReady(msg)
	case protocol.C2SPing:
		s.handlePing(msg)
	case protocol.C2SSkillSelect:
		s.handleSkillSelect(msg)
	case protocol.C2SSkillActivate:
		s.handleSkillActivate(msg)
	case protocol.C2SSpectateJoin:
		s.handleSpectateJoin(msg)
	case protocol.C2SSpectateInput:
		s.handleSpectateInput(msg)
	}
}

func (s *GameLoop) handlePing(msg *protocol.Message) {
	ping := &protocol.PingPayload{}
	if err := ping.UnmarshalBinary(msg.Payload); err != nil {
		return
	}
	now := network.NowMs()
	rtt := float64(0)
	if ping.ClientTimestamp > 0 && now >= ping.ClientTimestamp {
		rtt = float64(now - ping.ClientTimestamp)
		s.network.AddRTTSample(msg.PlayerID, rtt)
	}
	pong := &protocol.PongPayload{
		ClientTimestamp: ping.ClientTimestamp,
		ServerTimestamp: now,
		Sequence:        ping.Sequence,
	}
	data, _ := pong.MarshalBinary()
	resp := protocol.NewMessage(protocol.S2CPong, msg.PlayerID, data)
	s.network.Send(msg.PlayerID, resp)
}

func (s *GameLoop) handleJoin(msg *protocol.Message) {
	payload := &protocol.JoinPayload{}
	payload.UnmarshalBinary(msg.Payload)

	if payload.RoomID != "" {
		player := &room.Player{
			ID:      msg.PlayerID,
			Name:    payload.PlayerName,
			IsAlive: true,
		}
		s.rooms.JoinRoom(payload.RoomID, msg.PlayerID, player)
	} else {
		entry := &match.QueueEntry{
			PlayerID:  msg.PlayerID,
			MMR:       1000,
			EnterTime: time.Now().Unix(),
			Preferences: match.MatchPreferences{
				MaxPlayers: 10,
				MapName:    "Skeld",
			},
		}
		s.matcher.Enqueue(entry)
	}
	ack := protocol.NewMessage(protocol.S2CJoinAck, msg.PlayerID, nil)
	s.network.Send(msg.PlayerID, ack)
}

func (s *GameLoop) handleLeave(msg *protocol.Message) {
	s.rooms.LeaveRoom(msg.PlayerID)
	s.matcher.Dequeue(msg.PlayerID)
	s.anticheat.ClearPlayer(msg.PlayerID)
	s.lagComp.RemovePlayer(msg.PlayerID)
	s.spectateCast.LeaveSpectator(msg.PlayerID)
}

func (s *GameLoop) handleInput(msg *protocol.Message) {
	payload := &protocol.InputPayload{}
	payload.UnmarshalBinary(msg.Payload)
	r := s.rooms.GetPlayerRoom(msg.PlayerID)
	if r == nil {
		return
	}
	frameDt := float64(s.frameInterval) / float64(time.Second)
	r.ProcessInput(msg.PlayerID, payload, frameDt)
	r.Mu.RLock()
	p := r.Players[msg.PlayerID]
	r.Mu.RUnlock()
	if p != nil {
		now := time.Now().UnixMilli()
		rttMs, _ := s.network.GetRTT(msg.PlayerID)
		s.anticheat.SetPlayerRTT(msg.PlayerID, rttMs)
		s.anticheat.CheckSpeed(msg.PlayerID, p.X, p.Y, now)
	}
}

func (s *GameLoop) handleTaskAction(msg *protocol.Message) {
	payload := &protocol.TaskActionPayload{}
	payload.UnmarshalBinary(msg.Payload)
	r := s.rooms.GetPlayerRoom(msg.PlayerID)
	if r == nil {
		return
	}
	r.Mu.RLock()
	tm := r.TaskManager
	r.Mu.RUnlock()
	if tm == nil {
		return
	}
	rttMs, _ := s.network.GetRTT(msg.PlayerID)
	taskCfg := tm.GetConfig(payload.TaskID)
	taskType := -1
	taskDuration := 0.0
	if taskCfg != nil {
		taskType = taskCfg.Type
		taskDuration = taskCfg.Duration
	}
	state := tm.GetTaskState(payload.TaskID)
	startSec := int64(0)
	if state != nil {
		startSec = state.StartTime
	}
	if payload.ActionType == 2 {
		elapsedSec := float64(time.Now().Unix() - startSec)
		detection := s.anticheat.CheckTaskCompletion(msg.PlayerID, taskType, taskDuration, elapsedSec, rttMs)
		if detection != nil {
			_ = detection
		}
		tm.ValidateCompletion(payload.TaskID, msg.PlayerID, payload.ProgressData)
	} else {
		if payload.ActionType == 0 && state != nil && state.StartTime == 0 {
			state.StartTime = time.Now().Unix()
		}
		tm.UpdateProgress(payload.TaskID, msg.PlayerID, int(payload.ActionType))
	}
}

func (s *GameLoop) handleReport(msg *protocol.Message) {
	payload := &protocol.ReportPayload{}
	payload.UnmarshalBinary(msg.Payload)
	r := s.rooms.GetPlayerRoom(msg.PlayerID)
	if r == nil {
		return
	}
	if r.ProcessReport(msg.PlayerID, payload.BodyID) {
		r.StartVoting()
	}
}

func (s *GameLoop) handleVote(msg *protocol.Message) {
	payload := &protocol.VotePayload{}
	payload.UnmarshalBinary(msg.Payload)
	r := s.rooms.GetPlayerRoom(msg.PlayerID)
	if r == nil {
		return
	}
	done := r.ProcessVote(msg.PlayerID, payload.TargetID)
	if done {
		targetID, tie := r.CalculateVoteResult()
		if !tie && targetID != "" {
			r.EliminatePlayer(targetID)
		}
		r.Mu.Lock()
		r.Phase = room.PhasePlaying
		for _, b := range r.Bodies {
			b.Velocity.X = 0
			b.Velocity.Y = 0
		}
		r.Mu.Unlock()
	}
}

func (s *GameLoop) handleKill(msg *protocol.Message) {
	payload := &protocol.KillPayload{}
	payload.UnmarshalBinary(msg.Payload)
	r := s.rooms.GetPlayerRoom(msg.PlayerID)
	if r == nil {
		return
	}
	r.Mu.RLock()
	killer := r.Players[msg.PlayerID]
	victim := r.Players[payload.TargetID]
	var kx, ky, vx, vy float64
	if killer != nil {
		kx, ky = killer.X, killer.Y
	}
	if victim != nil {
		vx, vy = victim.X, victim.Y
	}
	r.Mu.RUnlock()
	if killer != nil && victim != nil {
		rttKiller, _ := s.network.GetRTT(msg.PlayerID)
		lagTime := uint64(0)
		if rttKiller > 0 {
			lagTime = network.NowMs() - uint64(rttKiller/2.0)
		}
		if pos, ok := s.lagComp.GetPlayerAt(payload.TargetID, lagTime); ok {
			vx, vy = pos[0], pos[1]
		}
		s.anticheat.CheckKillRange(killer.X, killer.Y, vx, vy, rttKiller)
	}
	r.ProcessKill(msg.PlayerID, payload.TargetID)
}

func (s *GameLoop) handleSabotage(msg *protocol.Message) {
	r := s.rooms.GetPlayerRoom(msg.PlayerID)
	if r == nil {
		return
	}
	r.TriggerSabotage(msg.PlayerID, 0)
}

func (s *GameLoop) handleReady(msg *protocol.Message) {
	r := s.rooms.GetPlayerRoom(msg.PlayerID)
	if r == nil {
		return
	}
	r.Mu.Lock()
	p, ok := r.Players[msg.PlayerID]
	if !ok {
		r.Mu.Unlock()
		return
	}
	p.Ready = true
	readyCount := 0
	for _, rp := range r.Players {
		if rp.Ready {
			readyCount++
		}
	}
	canStart := readyCount >= 4 && readyCount == len(r.Players) && r.Phase == room.PhaseLobby
	r.Mu.Unlock()
	if canStart {
		r.StartGame()
	}
}

func (s *GameLoop) handleSkillSelect(msg *protocol.Message) {
	payload := &protocol.SkillSelectPayload{}
	if err := payload.UnmarshalBinary(msg.Payload); err != nil {
		return
	}
	r := s.rooms.GetPlayerRoom(msg.PlayerID)
	if r == nil {
		return
	}
	r.SelectPlayerSkill(msg.PlayerID, payload.SkillID)
	inst, ok := r.SkillSnapshot(msg.PlayerID)
	if !ok {
		return
	}
	state := protocol.SkillStatePayload{
		PlayerID:     msg.PlayerID,
		SkillID:      inst.ID,
		IsActive:     inst.Active,
		CooldownLeft: float32(inst.CooldownLeft),
		DurationLeft: float32(inst.DurationLeft),
		ChargesLeft:  inst.ChargesLeft,
	}
	data, _ := state.MarshalBinary()
	resp := protocol.NewMessage(protocol.S2CSkillState, msg.PlayerID, data)
	s.network.Send(msg.PlayerID, resp)
}

func (s *GameLoop) handleSkillActivate(msg *protocol.Message) {
	r := s.rooms.GetPlayerRoom(msg.PlayerID)
	if r == nil {
		return
	}
	activated, cd, dur, charges := r.ActivatePlayerSkill(msg.PlayerID)
	_ = activated
	inst, ok := r.SkillSnapshot(msg.PlayerID)
	if !ok {
		return
	}
	state := protocol.SkillStatePayload{
		PlayerID:     msg.PlayerID,
		SkillID:      inst.ID,
		IsActive:     inst.Active,
		CooldownLeft: float32(cd),
		DurationLeft: float32(dur),
		ChargesLeft:  charges,
	}
	data, _ := state.MarshalBinary()
	resp := protocol.NewMessage(protocol.S2CSkillState, msg.PlayerID, data)
	s.network.Send(msg.PlayerID, resp)
}

func (s *GameLoop) handleSpectateJoin(msg *protocol.Message) {
	payload := &protocol.SpectateJoinPayload{}
	if err := payload.UnmarshalBinary(msg.Payload); err != nil {
		return
	}
	roomID := payload.RoomID
	if roomID == "" {
		r := s.rooms.GetPlayerRoom(msg.PlayerID)
		if r != nil {
			roomID = r.ID
		}
	}
	if roomID == "" {
		return
	}
	r := s.rooms.GetRoom(roomID)
	if r == nil {
		return
	}
	r.Mu.Lock()
	p, exists := r.Players[msg.PlayerID]
	if !exists {
		p = &room.Player{
			ID:          msg.PlayerID,
			Name:        msg.PlayerID,
			IsAlive:     false,
			IsSpectator: true,
			X:           50,
			Y:           50,
			Speed:       r.SpectatorSpeed,
		}
		r.Players[msg.PlayerID] = p
	} else {
		p.IsSpectator = true
		p.IsAlive = false
	}
	r.Mu.Unlock()
	s.spectateCast.JoinSpectator(msg.PlayerID, roomID)
}

func (s *GameLoop) handleSpectateInput(msg *protocol.Message) {
	payload := &protocol.SpectateInputPayload{}
	if err := payload.UnmarshalBinary(msg.Payload); err != nil {
		return
	}
	roomID, ok := s.spectateCast.PlayerRoom(msg.PlayerID)
	if !ok {
		return
	}
	r := s.rooms.GetRoom(roomID)
	if r == nil {
		return
	}
	r.Mu.Lock()
	defer r.Mu.Unlock()
	p, ok := r.Players[msg.PlayerID]
	if !ok || !p.IsSpectator {
		return
	}
	frameDt := float64(s.frameInterval) / float64(time.Second)
	if frameDt <= 0 {
		frameDt = 0.05
	}
	speed := r.SpectatorSpeed
	if speed < 1 {
		speed = 5.0
	}
	dx := float64(payload.X)
	dy := float64(payload.Y)
	l := dx*dx + dy*dy
	if l > 0.0001 {
		l = 1.0 / (l)
		dx *= l
		dy *= l
	}
	p.X += dx * speed * frameDt
	p.Y += dy * speed * frameDt
	if p.X < 0 {
		p.X = 0
	}
	if p.X > 100 {
		p.X = 100
	}
	if p.Y < 0 {
		p.Y = 0
	}
	if p.Y > 100 {
		p.Y = 100
	}
}
