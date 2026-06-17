package network

import (
	"math"
	"sync"
	"time"
)

const (
	DefaultSnapThreshold      float64 = 2.5
	DefaultInterpSmoothFactor float64 = 8.0
	DefaultMaxInterpTime      float64 = 0.25
	DefaultCommandBufferSize  int     = 64
	DefaultHistorySize        int     = 128
)

type Command struct {
	Frame   uint32
	InputX  float32
	InputY  float32
	Action  uint8
	DeltaT  float64
}

type SnapshotItem struct {
	ServerTime    uint64
	ServerFrame   uint32
	LocalPosition [2]float64
	LocalVelocity [2]float64
}

type RTTTracker struct {
	mu        sync.RWMutex
	samples   []float64
	avgRTT    float64
	smoothed  float64
	jitter    float64
	maxSize   int
}

func NewRTTTracker(maxSize int) *RTTTracker {
	if maxSize <= 0 {
		maxSize = 32
	}
	return &RTTTracker{
		samples: make([]float64, 0, maxSize),
		maxSize: maxSize,
	}
}

func (r *RTTTracker) AddSample(rttMs float64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if rttMs < 0 {
		rttMs = 0
	}
	r.samples = append(r.samples, rttMs)
	if len(r.samples) > r.maxSize {
		r.samples = r.samples[len(r.samples)-r.maxSize:]
	}
	sum := 0.0
	for _, s := range r.samples {
		sum += s
	}
	r.avgRTT = sum / float64(len(r.samples))
	if r.smoothed == 0 {
		r.smoothed = rttMs
	} else {
		r.smoothed = r.smoothed*0.875 + rttMs*0.125
	}
	if len(r.samples) >= 2 {
		jitterSum := 0.0
		for i := 1; i < len(r.samples); i++ {
			jitterSum += math.Abs(r.samples[i] - r.samples[i-1])
		}
		r.jitter = jitterSum / float64(len(r.samples)-1)
	}
}

func (r *RTTTracker) Avg() float64 {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.avgRTT
}

func (r *RTTTracker) Smoothed() float64 {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.smoothed
}

func (r *RTTTracker) Jitter() float64 {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.jitter
}

type PositionReconciler struct {
	mu             sync.Mutex
	targetPos      [2]float64
	currentPos     [2]float64
	currentVel     [2]float64
	history        []SnapshotItem
	commands       []Command
	lastSnapTime   uint64
	threshold      float64
	smoothFactor   float64
	interpAlpha    float64
	hardSnapCount  int
}

func NewPositionReconciler(threshold, smoothFactor float64) *PositionReconciler {
	if threshold <= 0 {
		threshold = DefaultSnapThreshold
	}
	if smoothFactor <= 0 {
		smoothFactor = DefaultInterpSmoothFactor
	}
	return &PositionReconciler{
		threshold:    threshold,
		smoothFactor: smoothFactor,
		history:      make([]SnapshotItem, 0, DefaultHistorySize),
		commands:     make([]Command, 0, DefaultCommandBufferSize),
	}
}

func (p *PositionReconciler) SetInitial(x, y float64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.currentPos[0] = x
	p.currentPos[1] = y
	p.targetPos[0] = x
	p.targetPos[1] = y
}

func (p *PositionReconciler) ApplyServerSnapshot(serverX, serverY float64, serverFrame uint32, serverTime uint64, playerSpeed float64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.targetPos[0] = serverX
	p.targetPos[1] = serverY
	p.lastSnapTime = serverTime
	dx := p.currentPos[0] - serverX
	dy := p.currentPos[1] - serverY
	dist := math.Sqrt(dx*dx + dy*dy)
	effectiveThreshold := p.threshold
	if playerSpeed > 0 {
		effectiveThreshold = p.threshold + playerSpeed*0.25
	}
	if dist > effectiveThreshold*3.0 {
		p.currentPos[0] = serverX
		p.currentPos[1] = serverY
		p.currentVel[0] = 0
		p.currentVel[1] = 0
		p.interpAlpha = 1.0
		p.hardSnapCount++
		return
	}
	if dist > effectiveThreshold {
		p.interpAlpha = 0.0
		return
	}
	if dist > 0.01 {
		p.interpAlpha = math.Max(0.0, p.interpAlpha)
	}
	p.history = append(p.history, SnapshotItem{
		ServerTime:    serverTime,
		ServerFrame:   serverFrame,
		LocalPosition: [2]float64{p.currentPos[0], p.currentPos[1]},
	})
	if len(p.history) > DefaultHistorySize {
		p.history = p.history[len(p.history)-DefaultHistorySize:]
	}
}

func (p *PositionReconciler) Update(dt float64, inputX, inputY float32, moveSpeed float64) (float64, float64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	dirX := float64(inputX)
	dirY := float64(inputY)
	lenSq := dirX*dirX + dirY*dirY
	if lenSq > 0.0001 {
		l := math.Sqrt(lenSq)
		dirX /= l
		dirY /= l
	}
	p.currentVel[0] = dirX * moveSpeed
	p.currentVel[1] = dirY * moveSpeed
	p.currentPos[0] += p.currentVel[0] * dt
	p.currentPos[1] += p.currentVel[1] * dt
	if p.interpAlpha < 1.0 {
		step := p.smoothFactor * dt
		if step > 1.0 {
			step = 1.0
		}
		p.interpAlpha += step
		if p.interpAlpha > 1.0 {
			p.interpAlpha = 1.0
		}
		a := p.interpAlpha
		p.currentPos[0] = p.currentPos[0]*(1-a) + p.targetPos[0]*a
		p.currentPos[1] = p.currentPos[1]*(1-a) + p.targetPos[1]*a
	}
	return p.currentPos[0], p.currentPos[1]
}

func (p *PositionReconciler) Current() (float64, float64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.currentPos[0], p.currentPos[1]
}

func (p *PositionReconciler) HardSnapCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.hardSnapCount
}

func (p *PositionReconciler) Error() float64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	dx := p.currentPos[0] - p.targetPos[0]
	dy := p.currentPos[1] - p.targetPos[1]
	return math.Sqrt(dx*dx + dy*dy)
}

func (p *PositionReconciler) PushCommand(cmd Command) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.commands = append(p.commands, cmd)
	if len(p.commands) > DefaultCommandBufferSize {
		p.commands = p.commands[len(p.commands)-DefaultCommandBufferSize:]
	}
}

func (p *PositionReconciler) ReplayFromFrame(serverFrame uint32, resolve func(f uint32, x, y float64) (float64, float64)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	startIdx := -1
	for i, c := range p.commands {
		if c.Frame > serverFrame {
			startIdx = i
			break
		}
	}
	if startIdx < 0 {
		return
	}
	px := p.targetPos[0]
	py := p.targetPos[1]
	for i := startIdx; i < len(p.commands); i++ {
		cmd := p.commands[i]
		px, py = resolve(cmd.Frame, px, py)
	}
	p.currentPos[0] = px
	p.currentPos[1] = py
	p.interpAlpha = 0.5
}

type InterpolationBuffer struct {
	mu      sync.Mutex
	buffer  []SnapshotItem
	maxSize int
	delayMs float64
}

func NewInterpolationBuffer(maxSize int, delayMs float64) *InterpolationBuffer {
	if maxSize <= 0 {
		maxSize = 64
	}
	if delayMs <= 0 {
		delayMs = 100
	}
	return &InterpolationBuffer{
		buffer:  make([]SnapshotItem, 0, maxSize),
		maxSize: maxSize,
		delayMs: delayMs,
	}
}

func (b *InterpolationBuffer) Push(item SnapshotItem) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for i := len(b.buffer) - 1; i >= 0; i-- {
		if b.buffer[i].ServerFrame < item.ServerFrame {
			b.buffer = append(b.buffer[:i+1], append([]SnapshotItem{item}, b.buffer[i+1:]...)...)
			break
		}
	}
	if len(b.buffer) == 0 {
		b.buffer = append(b.buffer, item)
	}
	if len(b.buffer) > b.maxSize {
		b.buffer = b.buffer[len(b.buffer)-b.maxSize:]
	}
}

func (b *InterpolationBuffer) Sample(currentServerTime uint64) ([2]float64, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	targetTime := currentServerTime - uint64(b.delayMs*1e6)
	if len(b.buffer) < 2 {
		if len(b.buffer) == 1 {
			return b.buffer[0].LocalPosition, true
		}
		return [2]float64{}, false
	}
	prev := b.buffer[0]
	next := b.buffer[len(b.buffer)-1]
	for i := 0; i < len(b.buffer)-1; i++ {
		if b.buffer[i].ServerTime <= targetTime && b.buffer[i+1].ServerTime >= targetTime {
			prev = b.buffer[i]
			next = b.buffer[i+1]
			break
		}
	}
	span := next.ServerTime - prev.ServerTime
	if span == 0 {
		return next.LocalPosition, true
	}
	t := float64(targetTime-prev.ServerTime) / float64(span)
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	result := [2]float64{
		prev.LocalPosition[0] + (next.LocalPosition[0]-prev.LocalPosition[0])*t,
		prev.LocalPosition[1] + (next.LocalPosition[1]-prev.LocalPosition[1])*t,
	}
	return result, true
}

type ServerLagCompensation struct {
	mu        sync.RWMutex
	history   map[string][]SnapshotItem
	rtt       map[string]*RTTTracker
	maxFrames int
}

func NewServerLagCompensation(maxFrames int) *ServerLagCompensation {
	if maxFrames <= 0 {
		maxFrames = 60
	}
	return &ServerLagCompensation{
		history:   make(map[string][]SnapshotItem),
		rtt:       make(map[string]*RTTTracker),
		maxFrames: maxFrames,
	}
}

func (lc *ServerLagCompensation) RecordPlayer(playerID string, frame uint32, serverTime uint64, x, y float64, vx, vy float64) {
	lc.mu.Lock()
	defer lc.mu.Unlock()
	h, ok := lc.history[playerID]
	if !ok {
		h = make([]SnapshotItem, 0, lc.maxFrames)
		lc.rtt[playerID] = NewRTTTracker(32)
	}
	h = append(h, SnapshotItem{
		ServerTime:    serverTime,
		ServerFrame:   frame,
		LocalPosition: [2]float64{x, y},
		LocalVelocity: [2]float64{vx, vy},
	})
	if len(h) > lc.maxFrames {
		h = h[len(h)-lc.maxFrames:]
	}
	lc.history[playerID] = h
}

func (lc *ServerLagCompensation) GetPlayerAt(playerID string, serverTime uint64) ([2]float64, bool) {
	lc.mu.RLock()
	defer lc.mu.RUnlock()
	h, ok := lc.history[playerID]
	if !ok || len(h) == 0 {
		return [2]float64{}, false
	}
	if len(h) == 1 {
		return h[0].LocalPosition, true
	}
	prev := h[0]
	next := h[len(h)-1]
	for i := 0; i < len(h)-1; i++ {
		if h[i].ServerTime <= serverTime && h[i+1].ServerTime >= serverTime {
			prev = h[i]
			next = h[i+1]
			break
		}
	}
	span := next.ServerTime - prev.ServerTime
	if span == 0 {
		return next.LocalPosition, true
	}
	t := float64(serverTime-prev.ServerTime) / float64(span)
	return [2]float64{
		prev.LocalPosition[0] + (next.LocalPosition[0]-prev.LocalPosition[0])*t,
		prev.LocalPosition[1] + (next.LocalPosition[1]-prev.LocalPosition[1])*t,
	}, true
}

func (lc *ServerLagCompensation) GetRTT(playerID string) *RTTTracker {
	lc.mu.RLock()
	defer lc.mu.RUnlock()
	r, ok := lc.rtt[playerID]
	if !ok {
		r = NewRTTTracker(32)
		lc.mu.RUnlock()
		lc.mu.Lock()
		lc.rtt[playerID] = r
		lc.mu.Unlock()
		lc.mu.RLock()
	}
	return r
}

func (lc *ServerLagCompensation) AddRTTSample(playerID string, rttMs float64) {
	lc.GetRTT(playerID).AddSample(rttMs)
}

func (lc *ServerLagCompensation) RemovePlayer(playerID string) {
	lc.mu.Lock()
	defer lc.mu.Unlock()
	delete(lc.history, playerID)
	delete(lc.rtt, playerID)
}

func NowMs() uint64 {
	return uint64(time.Now().UnixNano() / 1e6)
}
