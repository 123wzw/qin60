package spectate

import (
	"sync"

	"amongus-server/pkg/protocol"
)

type FrameSnapshot struct {
	Timestamp    uint64
	FrameNum     uint32
	Players      []protocol.PlayerState
	Tasks        []protocol.TaskState
	SabotageState protocol.SabotageState
	GamePhase    uint8
}

type DelayBuffer struct {
	mu          sync.RWMutex
	frames      []FrameSnapshot
	capacity    int
	delayMs     uint64
	readPos     int
}

func NewDelayBuffer(bufferWindowMs uint64, targetFPS int) *DelayBuffer {
	if bufferWindowMs == 0 {
		bufferWindowMs = 10000
	}
	if targetFPS <= 0 {
		targetFPS = 20
	}
	capacity := int(bufferWindowMs) / (1000 / targetFPS)
	if capacity < 10 {
		capacity = 10
	}
	return &DelayBuffer{
		frames:   make([]FrameSnapshot, 0, capacity),
		capacity: capacity,
		delayMs:  bufferWindowMs,
	}
}

func (db *DelayBuffer) SetDelay(delayMs uint64) {
	db.mu.Lock()
	defer db.mu.Unlock()
	db.delayMs = delayMs
}

func (db *DelayBuffer) DelayMs() uint64 {
	db.mu.RLock()
	defer db.mu.RUnlock()
	return db.delayMs
}

func (db *DelayBuffer) Push(fs FrameSnapshot) {
	db.mu.Lock()
	defer db.mu.Unlock()
	db.frames = append(db.frames, fs)
	if len(db.frames) > db.capacity {
		trim := len(db.frames) - db.capacity
		db.frames = db.frames[trim:]
	}
}

func (db *DelayBuffer) Latest() (FrameSnapshot, bool) {
	db.mu.RLock()
	defer db.mu.RUnlock()
	if len(db.frames) == 0 {
		return FrameSnapshot{}, false
	}
	return db.frames[len(db.frames)-1], true
}

func (db *DelayBuffer) SampleAt(requestTime uint64) (FrameSnapshot, bool) {
	db.mu.RLock()
	defer db.mu.RUnlock()
	n := len(db.frames)
	if n == 0 {
		return FrameSnapshot{}, false
	}
	targetTime := requestTime - db.delayMs
	earliest := db.frames[0].Timestamp
	latest := db.frames[n-1].Timestamp
	if targetTime <= earliest {
		return db.frames[0], false
	}
	if targetTime >= latest {
		return db.frames[n-1], true
	}
	lo, hi := 0, n-1
	for lo+1 < hi {
		mid := (lo + hi) / 2
		if db.frames[mid].Timestamp <= targetTime {
			lo = mid
		} else {
			hi = mid
		}
	}
	return db.frames[lo], true
}

func (db *DelayBuffer) SampleDelayed(nowMs uint64) (FrameSnapshot, bool) {
	return db.SampleAt(nowMs)
}

func (db *DelayBuffer) Size() int {
	db.mu.RLock()
	defer db.mu.RUnlock()
	return len(db.frames)
}
