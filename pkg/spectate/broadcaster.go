package spectate

import (
	"context"
	"sync"
	"time"

	"amongus-server/pkg/network"
	"amongus-server/pkg/protocol"
)

type Broadcaster struct {
	mu          sync.RWMutex
	net         *network.Server
	roomBuffers map[string]*DelayBuffer
	spectators  map[string]string
	delayMs     uint64
	fps         int
	running     bool
	ctx         context.Context
	cancel      context.CancelFunc
	wg          sync.WaitGroup
}

func NewBroadcaster(net *network.Server, delayMs uint64, fps int) *Broadcaster {
	if fps <= 0 {
		fps = 10
	}
	if delayMs == 0 {
		delayMs = 10000
	}
	return &Broadcaster{
		net:         net,
		roomBuffers: make(map[string]*DelayBuffer),
		spectators:  make(map[string]string),
		delayMs:     delayMs,
		fps:         fps,
	}
}

func (b *Broadcaster) Start() {
	b.mu.Lock()
	if b.running {
		b.mu.Unlock()
		return
	}
	b.running = true
	b.ctx, b.cancel = context.WithCancel(context.Background())
	b.mu.Unlock()
	go b.broadcastLoop()
}

func (b *Broadcaster) Stop() {
	b.mu.Lock()
	if !b.running {
		b.mu.Unlock()
		return
	}
	b.running = false
	b.cancel()
	b.mu.Unlock()
	b.wg.Wait()
}

func (b *Broadcaster) GetOrCreateBuffer(roomID string, targetFPS int) *DelayBuffer {
	b.mu.Lock()
	defer b.mu.Unlock()
	buf, ok := b.roomBuffers[roomID]
	if !ok {
		buf = NewDelayBuffer(b.delayMs+1000, targetFPS)
		b.roomBuffers[roomID] = buf
	}
	return buf
}

func (b *Broadcaster) PushFrame(roomID string, fs FrameSnapshot) {
	b.GetOrCreateBuffer(roomID, 20).Push(fs)
}

func (b *Broadcaster) JoinSpectator(playerID, roomID string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.spectators[playerID] = roomID
	if _, ok := b.roomBuffers[roomID]; !ok {
		b.roomBuffers[roomID] = NewDelayBuffer(b.delayMs+1000, 20)
	}
}

func (b *Broadcaster) LeaveSpectator(playerID string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.spectators, playerID)
}

func (b *Broadcaster) PlayerRoom(playerID string) (string, bool) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	r, ok := b.spectators[playerID]
	return r, ok
}

func (b *Broadcaster) RoomSpectators(roomID string) []string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	out := make([]string, 0, 8)
	for pid, rid := range b.spectators {
		if rid == roomID {
			out = append(out, pid)
		}
	}
	return out
}

func (b *Broadcaster) RemoveRoom(roomID string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.roomBuffers, roomID)
	toDelete := make([]string, 0, 8)
	for pid, rid := range b.spectators {
		if rid == roomID {
			toDelete = append(toDelete, pid)
		}
	}
	for _, pid := range toDelete {
		delete(b.spectators, pid)
	}
}

func (b *Broadcaster) broadcastLoop() {
	b.wg.Add(1)
	defer b.wg.Done()
	interval := time.Second / time.Duration(b.fps)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-b.ctx.Done():
			return
		case <-ticker.C:
			b.flush()
		}
	}
}

func (b *Broadcaster) flush() {
	nowMs := uint64(time.Now().UnixMilli())
	b.mu.RLock()
	rooms := make(map[string][]string)
	for pid, rid := range b.spectators {
		rooms[rid] = append(rooms[rid], pid)
	}
	buffers := make(map[string]*DelayBuffer)
	for rid := range rooms {
		if bf, ok := b.roomBuffers[rid]; ok {
			buffers[rid] = bf
		}
	}
	b.mu.RUnlock()
	for rid, pids := range rooms {
		buf, ok := buffers[rid]
		if !ok || len(pids) == 0 {
			continue
		}
		fs, _ := buf.SampleDelayed(nowMs)
		payload := protocol.SpectateStatePayload{
			Timestamp:     fs.Timestamp,
			FrameNum:      fs.FrameNum,
			Players:       fs.Players,
			Tasks:         fs.Tasks,
			SabotageState: fs.SabotageState,
			GamePhase:     fs.GamePhase,
		}
		data, err := payload.MarshalBinary()
		if err != nil {
			continue
		}
		for _, pid := range pids {
			msg := protocol.NewMessage(protocol.S2CSpectateState, pid, data)
			b.net.Send(pid, msg)
		}
	}
}
