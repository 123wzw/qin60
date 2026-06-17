package room

import (
	"errors"
	"math"
	"math/rand"
	"sync"
	"time"

	"github.com/google/uuid"

	"amongus-server/pkg/fog"
	"amongus-server/pkg/physics"
	"amongus-server/pkg/protocol"
	"amongus-server/pkg/skill"
	"amongus-server/pkg/task"
)

const (
	RoleCrewmate uint8 = 0
	RoleImpostor uint8 = 1
)

const (
	PhaseLobby    uint8 = 0
	PhasePlaying  uint8 = 1
	PhaseMeeting  uint8 = 2
	PhaseVoting   uint8 = 3
	PhaseGameOver uint8 = 4
)

const (
	WinCrewmate   int = 0
	WinImpostor   int = 1
	WinNone       int = -1
)

const (
	SabotageReactor int = 0
	SabotageO2      int = 1
	SabotageLights  int = 2
	SabotageComms   int = 3
)

const (
	PlayerSpeed     float64 = 2.5
	KillCooldown    float64 = 20.0
	KillRange       float64 = 1.5
	ReportRange     float64 = 1.5
	VisionRadius    float64 = 7.0
	DefaultRadius   float64 = 0.4
	CollisionLayer  uint8   = 1
)

type Player struct {
	ID             string
	Name           string
	Role           uint8
	IsAlive        bool
	IsSpectator    bool
	SkillID        uint8
	X              float64
	Y              float64
	Direction      uint8
	Speed          float64
	MMR            int
	VoteTarget     string
	Ready          bool
	KillCooldown   float64
	LastKillTime   int64
	TaskIDs        []string
	CompletedTasks int
	mu             sync.RWMutex
}

func (p *Player) Lock()      { p.mu.Lock() }
func (p *Player) Unlock()    { p.mu.Unlock() }
func (p *Player) RLock()     { p.mu.RLock() }
func (p *Player) RUnlock()   { p.mu.RUnlock() }
func (p *Player) GetID() string                { return p.ID }
func (p *Player) GetPosition() (float64, float64) { return p.X, p.Y }
func (p *Player) IsAlive() bool                { return p.IsAlive }

type DeadBody struct {
	ID       string
	PlayerID string
	X        float64
	Y        float64
	Reported bool
}

type Room struct {
	Mu              sync.RWMutex
	ID              string
	Players         map[string]*Player
	Phase           uint8
	MaxPlayers      int
	ImpostorCount   int
	MapName         string
	FrameNum        uint32
	TaskManager     *task.TaskManager
	PhysicsWorld    *physics.World
	VisionSystem    *fog.VisionSystem
	SkillManager    *skill.Manager
	Bodies          map[string]*physics.RigidBody
	DeadBodies      map[string]*DeadBody
	StartTime       int64
	MeetingCaller   string
	SabotageActive  bool
	SabotageType    int
	SabotageEndTime int64
	Votes           map[string]string
	Voted           map[string]bool
	TaskAssignment  map[string][]string
	Winner          int
	SpectatorSpeed  float64
}

func NewRoom(id string, maxPlayers, impostorCount int) *Room {
	r := &Room{
		ID:             id,
		Players:        make(map[string]*Player),
		Phase:          PhaseLobby,
		MaxPlayers:     maxPlayers,
		ImpostorCount:  impostorCount,
		MapName:        "Skeld",
		TaskManager:    task.NewTaskManager("configs/tasks"),
		PhysicsWorld:   physics.NewWorld(),
		VisionSystem:   fog.NewVisionSystem(100.0, 100.0, 1.0),
		SkillManager:   skill.NewManager(nil),
		Bodies:         make(map[string]*physics.RigidBody),
		DeadBodies:     make(map[string]*DeadBody),
		Votes:          make(map[string]string),
		Voted:          make(map[string]bool),
		TaskAssignment: make(map[string][]string),
		Winner:         WinNone,
		SpectatorSpeed: 5.0,
	}
	r.setupDefaultMap()
	return r
}

func (r *Room) setupDefaultMap() {
	r.VisionSystem.AddWall(fog.Wall{X1: 10, Y1: 10, X2: 90, Y2: 10})
	r.VisionSystem.AddWall(fog.Wall{X1: 90, Y1: 10, X2: 90, Y2: 90})
	r.VisionSystem.AddWall(fog.Wall{X1: 90, Y1: 90, X2: 10, Y2: 90})
	r.VisionSystem.AddWall(fog.Wall{X1: 10, Y1: 90, X2: 10, Y2: 10})
	r.VisionSystem.AddWall(fog.Wall{X1: 30, Y1: 10, X2: 30, Y2: 40})
	r.VisionSystem.AddWall(fog.Wall{X1: 70, Y1: 60, X2: 70, Y2: 90})
	r.VisionSystem.AddWall(fog.Wall{X1: 50, Y1: 30, X2: 50, Y2: 50})

	walls := []physics.AABB{
		*physics.NewAABB(9, 9, 91, 10),
		*physics.NewAABB(9, 9, 10, 91),
		*physics.NewAABB(89, 9, 91, 91),
		*physics.NewAABB(9, 89, 91, 91),
		*physics.NewAABB(29, 9, 31, 40),
		*physics.NewAABB(69, 59, 71, 91),
		*physics.NewAABB(49, 29, 51, 50),
	}
	for i := range walls {
		body := &physics.RigidBody{
			ID:       "wall_" + uuid.New().String(),
			Shape:    &walls[i],
			IsStatic: true,
			Layer:    CollisionLayer,
		}
		r.PhysicsWorld.AddBody(body)
	}
}

func (r *Room) AddPlayer(p *Player) error {
	r.Mu.Lock()
	defer r.Mu.Unlock()
	if r.Phase != PhaseLobby {
		return errors.New("game already started")
	}
	if len(r.Players) >= r.MaxPlayers {
		return errors.New("room full")
	}
	r.Players[p.ID] = p
	return nil
}

func (r *Room) RemovePlayer(playerID string) error {
	r.Mu.Lock()
	defer r.Mu.Unlock()
	delete(r.Players, playerID)
	if body, ok := r.Bodies[playerID]; ok {
		r.PhysicsWorld.RemoveBody(body.ID)
		delete(r.Bodies, playerID)
	}
	r.SkillManager.RemovePlayer(playerID)
	return nil
}

func (r *Room) AssignRoles() {
	r.Mu.Lock()
	defer r.Mu.Unlock()
	ids := make([]string, 0, len(r.Players))
	for id := range r.Players {
		ids = append(ids, id)
	}
	rand.Seed(time.Now().UnixNano())
	rand.Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
	for i, id := range ids {
		if i < r.ImpostorCount {
			r.Players[id].Role = RoleImpostor
		} else {
			r.Players[id].Role = RoleCrewmate
		}
	}
}

func (r *Room) StartGame() error {
	r.Mu.Lock()
	defer r.Mu.Unlock()
	if len(r.Players) < 4 {
		return errors.New("need at least 4 players")
	}
	r.AssignRoles()

	cfgs := r.TaskManager.GenerateDefaultConfigs()
	cfgIDs := make([]string, 0, len(cfgs))
	for id := range cfgs {
		cfgIDs = append(cfgIDs, id)
	}
	rand.Shuffle(len(cfgIDs), func(i, j int) { cfgIDs[i], cfgIDs[j] = cfgIDs[j], cfgIDs[i] })

	taskIdx := 0
	for id, p := range r.Players {
		p.IsAlive = true
		p.CompletedTasks = 0
		p.VoteTarget = ""
		p.KillCooldown = KillCooldown
		p.Speed = PlayerSpeed
		playerTasks := make([]string, 4)
		for i := 0; i < 4 && taskIdx < len(cfgIDs); i++ {
			playerTasks[i] = cfgIDs[taskIdx]
			r.TaskManager.AssignTask(cfgIDs[taskIdx], id)
			taskIdx++
			if taskIdx >= len(cfgIDs) {
				taskIdx = 0
			}
		}
		p.TaskIDs = playerTasks
		r.TaskAssignment[id] = playerTasks

		x := 20.0 + rand.Float64()*60.0
		y := 20.0 + rand.Float64()*60.0
		p.X, p.Y = x, y
		circle := &physics.Circle{Center: physics.Vec2{X: x, Y: y}, Radius: DefaultRadius}
		body := &physics.RigidBody{
			ID:       "player_" + id,
			Shape:    circle,
			Mass:     1.0,
			IsStatic: false,
			Layer:    CollisionLayer,
		}
		r.PhysicsWorld.AddBody(body)
		r.Bodies[id] = body
	}

	r.Phase = PhasePlaying
	r.FrameNum = 0
	r.StartTime = time.Now().UnixNano()
	r.Votes = make(map[string]string)
	r.Voted = make(map[string]bool)
	r.Winner = WinNone
	return nil
}

func (r *Room) GetSnapshot() *protocol.SnapshotPayload {
	r.Mu.RLock()
	defer r.Mu.RUnlock()
	snap := &protocol.SnapshotPayload{
		FrameNum:  r.FrameNum,
		Players:   make([]protocol.PlayerState, 0, len(r.Players)),
		Tasks:     make([]protocol.TaskState, 0),
		GamePhase: r.Phase,
	}
	for _, p := range r.Players {
		snap.Players = append(snap.Players, protocol.PlayerState{
			ID:          p.ID,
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
		snap.Tasks = append(snap.Tasks, protocol.TaskState{
			TaskID:   t.ConfigID,
			Status:   status,
			Progress: progress,
		})
	}
	snap.SabotageState = protocol.SabotageState{
		IsActive:      r.SabotageActive,
		SabotageType:  uint8(r.SabotageType),
		TimeRemaining: 0,
	}
	if r.SabotageActive && r.SabotageEndTime > 0 {
		remaining := float64(r.SabotageEndTime-time.Now().UnixNano()) / float64(time.Second)
		if remaining < 0 {
			remaining = 0
		}
		snap.SabotageState.TimeRemaining = float32(remaining)
	}
	return snap
}

func (r *Room) GetVisibleSnapshot(observerID string) *protocol.SnapshotPayload {
	snap := r.GetSnapshot()
	r.Mu.RLock()
	defer r.Mu.RUnlock()
	observer, ok := r.Players[observerID]
	if !ok {
		return snap
	}
	if observer.IsSpectator {
		return snap
	}
	mod := r.SkillManager.GetModifiers(observerID)
	visionR := VisionRadius + mod.VisionAdd
	if visionR < 1 {
		visionR = 1
	}
	entities := make([]fog.ObservableEntity, 0, len(r.Players))
	for _, p := range r.Players {
		entities = append(entities, p)
	}
	visibleIDs := r.VisionSystem.GetVisiblePlayers(observer.X, observer.Y, visionR, entities)
	visibleMap := make(map[string]bool)
	for _, id := range visibleIDs {
		visibleMap[id] = true
	}
	visibleMap[observerID] = true
	filtered := make([]protocol.PlayerState, 0, len(snap.Players))
	for _, ps := range snap.Players {
		player := r.Players[ps.ID]
		if !ps.IsAlive {
			filtered = append(filtered, ps)
			continue
		}
		if visibleMap[ps.ID] {
			filtered = append(filtered, ps)
			continue
		}
		if mod.XrayActive {
			filtered = append(filtered, ps)
			continue
		}
		if observer.Role == RoleImpostor && player != nil && player.Role == RoleImpostor {
			filtered = append(filtered, ps)
			continue
		}
	}
	snap.Players = filtered
	return snap
}

func (r *Room) ProcessInput(playerID string, input *protocol.InputPayload, frameDt float64) {
	r.Mu.Lock()
	defer r.Mu.Unlock()
	if r.Phase != PhasePlaying {
		return
	}
	p, ok := r.Players[playerID]
	if !ok {
		return
	}
	p.Direction = input.Action
	if p.IsSpectator {
		if frameDt <= 0 {
			frameDt = 0.05
		}
		dir := physics.Vec2{X: float64(input.X), Y: float64(input.Y)}
		if dir.Length() > 0 {
			dir = dir.Normalize()
		}
		p.X += dir.X * r.SpectatorSpeed * frameDt
		p.Y += dir.Y * r.SpectatorSpeed * frameDt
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
		return
	}
	if !p.IsAlive {
		return
	}
	if input.Action == 1 {
		body, ok := r.Bodies[playerID]
		if ok {
			mod := r.SkillManager.GetModifiers(playerID)
			effSpeed := p.Speed * mod.SpeedMul
			dir := physics.Vec2{X: float64(input.X), Y: float64(input.Y)}
			if dir.Length() > 0 {
				dir = dir.Normalize()
			}
			body.Velocity = dir.Mul(effSpeed)
		}
	}
}

func (r *Room) SyncPositions() {
	r.Mu.Lock()
	defer r.Mu.Unlock()
	for id, body := range r.Bodies {
		if p, ok := r.Players[id]; ok {
			pos := body.Shape.Position()
			p.X = pos.X
			p.Y = pos.Y
		}
	}
}

func (r *Room) ProcessKill(killerID, targetID string) (bool, string) {
	r.Mu.Lock()
	defer r.Mu.Unlock()
	if r.Phase != PhasePlaying {
		return false, "game not in progress"
	}
	killer, ok := r.Players[killerID]
	if !ok || killer.Role != RoleImpostor || !killer.IsAlive {
		return false, "invalid killer"
	}
	now := time.Now().UnixNano()
	elapsed := float64(now-killer.LastKillTime) / float64(time.Second)
	if elapsed < killer.KillCooldown {
		return false, "kill on cooldown"
	}
	target, ok := r.Players[targetID]
	if !ok || !target.IsAlive || target.Role != RoleCrewmate {
		return false, "invalid target"
	}
	dx := killer.X - target.X
	dy := killer.Y - target.Y
	dist := math.Sqrt(dx*dx + dy*dy)
	if dist > KillRange {
		return false, "target out of range"
	}
	if consumed, _ := r.SkillManager.ConsumeShield(targetID); consumed {
		return false, "target shielded"
	}
	target.IsAlive = false
	target.IsSpectator = true
	killer.LastKillTime = now
	bodyID := uuid.New().String()
	r.DeadBodies[bodyID] = &DeadBody{
		ID:       bodyID,
		PlayerID: targetID,
		X:        target.X,
		Y:        target.Y,
		Reported: false,
	}
	if rb, ok := r.Bodies[targetID]; ok {
		r.PhysicsWorld.RemoveBody(rb.ID)
		delete(r.Bodies, targetID)
	}
	return true, ""
}

func (r *Room) ProcessReport(reporterID, bodyID string) bool {
	r.Mu.Lock()
	defer r.Mu.Unlock()
	if r.Phase != PhasePlaying {
		return false
	}
	reporter, ok := r.Players[reporterID]
	if !ok || !reporter.IsAlive {
		return false
	}
	body, ok := r.DeadBodies[bodyID]
	if !ok || body.Reported {
		return false
	}
	dx := reporter.X - body.X
	dy := reporter.Y - body.Y
	dist := math.Sqrt(dx*dx + dy*dy)
	if dist > ReportRange {
		return false
	}
	body.Reported = true
	r.Phase = PhaseMeeting
	r.MeetingCaller = reporterID
	for _, b := range r.Bodies {
		b.Velocity = physics.ZeroVec
	}
	return true
}

func (r *Room) StartVoting() {
	r.Mu.Lock()
	defer r.Mu.Unlock()
	r.Phase = PhaseVoting
	r.Votes = make(map[string]string)
	r.Voted = make(map[string]bool)
}

func (r *Room) ProcessVote(voterID, targetID string) bool {
	r.Mu.Lock()
	defer r.Mu.Unlock()
	if r.Phase != PhaseVoting {
		return false
	}
	if r.Voted[voterID] {
		return false
	}
	voter, ok := r.Players[voterID]
	if !ok || !voter.IsAlive {
		return false
	}
	r.Votes[voterID] = targetID
	r.Voted[voterID] = true
	aliveCount := 0
	for _, p := range r.Players {
		if p.IsAlive {
			aliveCount++
		}
	}
	return len(r.Voted) >= aliveCount
}

func (r *Room) CalculateVoteResult() (string, bool) {
	r.Mu.RLock()
	defer r.Mu.RUnlock()
	counts := make(map[string]int)
	for _, target := range r.Votes {
		counts[target]++
	}
	maxCount := 0
	maxTarget := ""
	tie := false
	for t, c := range counts {
		if c > maxCount {
			maxCount = c
			maxTarget = t
			tie = false
		} else if c == maxCount {
			tie = true
		}
	}
	if tie {
		return "", true
	}
	return maxTarget, false
}

func (r *Room) EliminatePlayer(playerID string) {
	r.Mu.Lock()
	defer r.Mu.Unlock()
	if p, ok := r.Players[playerID]; ok {
		p.IsAlive = false
		p.IsSpectator = true
		if rb, ok := r.Bodies[playerID]; ok {
			r.PhysicsWorld.RemoveBody(rb.ID)
			delete(r.Bodies, playerID)
		}
	}
}

func (r *Room) CheckWinCondition() (int, bool) {
	r.Mu.RLock()
	defer r.Mu.RUnlock()
	crewAlive := 0
	impAlive := 0
	for _, p := range r.Players {
		if p.IsAlive {
			if p.Role == RoleCrewmate {
				crewAlive++
			} else {
				impAlive++
			}
		}
	}
	if impAlive == 0 {
		return WinCrewmate, true
	}
	if crewAlive <= impAlive {
		return WinImpostor, true
	}
	totalTasks := 0
	doneTasks := 0
	for _, idList := range r.TaskAssignment {
		for _, tid := range idList {
			totalTasks++
			ts := r.TaskManager.GetTaskState(tid)
			if ts != nil && ts.IsCompleted {
				doneTasks++
			}
		}
	}
	if totalTasks > 0 && doneTasks >= totalTasks {
		return WinCrewmate, true
	}
	if r.SabotageActive && r.SabotageEndTime > 0 &&
		time.Now().UnixNano() > r.SabotageEndTime &&
		(r.SabotageType == SabotageReactor || r.SabotageType == SabotageO2) {
		return WinImpostor, true
	}
	return WinNone, false
}

func (r *Room) TriggerSabotage(impostorID string, saboType int) (bool, string) {
	r.Mu.Lock()
	defer r.Mu.Unlock()
	if r.Phase != PhasePlaying {
		return false, "not in play"
	}
	p, ok := r.Players[impostorID]
	if !ok || !p.IsAlive || p.Role != RoleImpostor {
		return false, "unauthorized"
	}
	if r.SabotageActive {
		return false, "sabotage active"
	}
	r.SabotageActive = true
	r.SabotageType = saboType
	duration := int64(60)
	if saboType == SabotageReactor || saboType == SabotageO2 {
		duration = 45
	}
	r.SabotageEndTime = time.Now().UnixNano() + duration*int64(time.Second)
	return true, ""
}

func (r *Room) FixSabotage(playerID string, saboType int) bool {
	r.Mu.Lock()
	defer r.Mu.Unlock()
	p, ok := r.Players[playerID]
	if !ok || !p.IsAlive || p.Role != RoleCrewmate {
		return false
	}
	if !r.SabotageActive || r.SabotageType != saboType {
		return false
	}
	r.SabotageActive = false
	r.SabotageEndTime = 0
	return true
}

func (r *Room) GetAlivePlayers() []*Player {
	r.Mu.RLock()
	defer r.Mu.RUnlock()
	result := make([]*Player, 0)
	for _, p := range r.Players {
		if p.IsAlive {
			result = append(result, p)
		}
	}
	return result
}

func (r *Room) GetCrewmateCount() int {
	r.Mu.RLock()
	defer r.Mu.RUnlock()
	n := 0
	for _, p := range r.Players {
		if p.Role == RoleCrewmate {
			n++
		}
	}
	return n
}

func (r *Room) GetImpostorCount() int {
	r.Mu.RLock()
	defer r.Mu.RUnlock()
	n := 0
	for _, p := range r.Players {
		if p.Role == RoleImpostor {
			n++
		}
	}
	return n
}

func (r *Room) Tick(dt float64) {
	r.SkillManager.Tick(dt)
}

func (r *Room) SelectPlayerSkill(playerID string, skillID uint8) bool {
	r.Mu.Lock()
	defer r.Mu.Unlock()
	if r.Phase != PhaseLobby {
		return false
	}
	p, ok := r.Players[playerID]
	if !ok {
		return false
	}
	if !r.SkillManager.SelectSkill(playerID, skillID) {
		return false
	}
	p.SkillID = skillID
	return true
}

func (r *Room) ActivatePlayerSkill(playerID string) (activated bool, cdLeft, durLeft float64, chargesLeft uint8) {
	r.Mu.Lock()
	defer r.Mu.Unlock()
	if r.Phase != PhasePlaying {
		return false, 0, 0, 0
	}
	p, ok := r.Players[playerID]
	if !ok || !p.IsAlive {
		return false, 0, 0, 0
	}
	activated, cdLeft, chargesLeft = r.SkillManager.Activate(playerID)
	_, inst := r.SkillManager.Snapshot(playerID)
	if inst != nil {
		durLeft = inst.DurationLeft
	}
	return activated, cdLeft, durLeft, chargesLeft
}

func (r *Room) SkillSnapshot(playerID string) (skill.SkillInstance, bool) {
	return r.SkillManager.Snapshot(playerID)
}
