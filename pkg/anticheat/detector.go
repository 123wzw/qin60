package anticheat

import (
	"fmt"
	"math"
	"sort"
	"sync"
	"time"
)

const (
	CheatSpeedHack   = 0
	CheatInstantTask = 1
	CheatVisionHack  = 2
	CheatKillRange   = 3
	CheatTeleport    = 4
)

const (
	TaskWiring    = 0
	TaskMemory    = 1
	TaskSlider    = 2
	TaskDownload  = 3
	TaskSwipeCard = 4
	MaxTaskType   = 5
)

type Detection struct {
	PlayerID   string
	CheatType  int
	Details    string
	Severity   float64
	Timestamp  int64
}

type AntiCheatConfig struct {
	SpeedThreshold  float64
	TaskMinTime     float64
	KillMaxRange    float64
	VisionMaxRange  float64
	TaskThresholds  [MaxTaskType]TaskThresholdConfig
	ReportThreshold float64
}

type TaskThresholdConfig struct {
	BaseMinTime   float64
	RatioMinTime  float64
	ZScoreThreshold float64
	MinSamples    int
}

type PlayerTrack struct {
	LastX          float64
	LastY          float64
	LastTime       int64
	LastTaskStart  int64
	SpeedSamples   []float64
	SuspicionScore float64
	RTT            float64
	LastKillTime   int64
	taskHistory    [MaxTaskType][]float64
	detections     []Detection
}

type TaskStats struct {
	mu       sync.RWMutex
	samples  [MaxTaskType][]float64
	computed [MaxTaskType]bool
	mean     [MaxTaskType]float64
	stddev   [MaxTaskType]float64
}

type AntiCheat struct {
	detections     map[string][]Detection
	playerStates   map[string]*PlayerTrack
	mu             sync.RWMutex
	speedThreshold float64
	taskMinTime    float64
	killMaxRange   float64
	visionMaxRange float64
	taskCfg        [MaxTaskType]TaskThresholdConfig
	reportThreshold float64
	globalStats    *TaskStats
}

func DefaultTaskThresholds() [MaxTaskType]TaskThresholdConfig {
	return [MaxTaskType]TaskThresholdConfig{
		TaskWiring:    {BaseMinTime: 1.2, RatioMinTime: 0.20, ZScoreThreshold: -2.5, MinSamples: 30},
		TaskMemory:    {BaseMinTime: 2.0, RatioMinTime: 0.25, ZScoreThreshold: -2.5, MinSamples: 30},
		TaskSlider:    {BaseMinTime: 1.5, RatioMinTime: 0.15, ZScoreThreshold: -2.0, MinSamples: 30},
		TaskDownload:  {BaseMinTime: 4.0, RatioMinTime: 0.90, ZScoreThreshold: -3.0, MinSamples: 20},
		TaskSwipeCard: {BaseMinTime: 0.4, RatioMinTime: 0.10, ZScoreThreshold: -2.0, MinSamples: 50},
	}
}

func NewAntiCheat(config AntiCheatConfig) *AntiCheat {
	thresholds := config.TaskThresholds
	empty := true
	for _, t := range thresholds {
		if t.BaseMinTime > 0 || t.RatioMinTime > 0 {
			empty = false
			break
		}
	}
	if empty {
		thresholds = DefaultTaskThresholds()
	}
	if config.SpeedThreshold <= 0 {
		config.SpeedThreshold = 8.0
	}
	if config.TaskMinTime <= 0 {
		config.TaskMinTime = 0.5
	}
	if config.KillMaxRange <= 0 {
		config.KillMaxRange = 2.5
	}
	if config.VisionMaxRange <= 0 {
		config.VisionMaxRange = 12.0
	}
	if config.ReportThreshold <= 0 {
		config.ReportThreshold = 3.0
	}
	return &AntiCheat{
		detections:      make(map[string][]Detection),
		playerStates:    make(map[string]*PlayerTrack),
		speedThreshold:  config.SpeedThreshold,
		taskMinTime:     config.TaskMinTime,
		killMaxRange:    config.KillMaxRange,
		visionMaxRange:  config.VisionMaxRange,
		taskCfg:         thresholds,
		reportThreshold: config.ReportThreshold,
		globalStats:     &TaskStats{},
	}
}

func (ac *AntiCheat) getOrCreateTrack(playerID string) *PlayerTrack {
	t, ok := ac.playerStates[playerID]
	if !ok {
		t = &PlayerTrack{
			SpeedSamples: make([]float64, 0, 20),
			detections:   make([]Detection, 0, 8),
		}
		ac.playerStates[playerID] = t
	}
	return t
}

func (ac *AntiCheat) RecordPlayerState(playerID string, x, y float64, timestamp int64) {
	ac.mu.Lock()
	defer ac.mu.Unlock()
	t := ac.getOrCreateTrack(playerID)
	if t.LastTime > 0 {
		dtMs := timestamp - t.LastTime
		if dtMs > 0 {
			dt := float64(dtMs) / 1000.0
			dx := x - t.LastX
			dy := y - t.LastY
			dist := math.Sqrt(dx*dx + dy*dy)
			speed := dist / dt
			if dt > 0.005 && speed > 0 {
				t.SpeedSamples = append(t.SpeedSamples, speed)
				if len(t.SpeedSamples) > 20 {
					t.SpeedSamples = t.SpeedSamples[len(t.SpeedSamples)-20:]
				}
			}
		}
	}
	t.LastX = x
	t.LastY = y
	t.LastTime = timestamp
}

func (ac *AntiCheat) RecordPlayerRTT(playerID string, rttMs float64) {
	ac.mu.Lock()
	defer ac.mu.Unlock()
	t := ac.getOrCreateTrack(playerID)
	t.RTT = rttMs
}

func (ac *AntiCheat) SetPlayerRTT(playerID string, rttMs float64) {
	ac.RecordPlayerRTT(playerID, rttMs)
}

func (ac *AntiCheat) getEffectiveSpeedThreshold(track *PlayerTrack) float64 {
	base := ac.speedThreshold
	if len(track.SpeedSamples) >= 5 {
		sum := 0.0
		for _, s := range track.SpeedSamples {
			sum += s
		}
		avg := sum / float64(len(track.SpeedSamples))
		extra := math.Max(0, avg*0.5)
		return base + extra
	}
	return base * 1.1
}

func (ac *AntiCheat) CheckSpeed(playerID string, newX, newY float64, timestamp int64) *Detection {
	ac.mu.Lock()
	defer ac.mu.Unlock()
	track, exists := ac.playerStates[playerID]
	if !exists || track.LastTime == 0 {
		return nil
	}
	dtMs := timestamp - track.LastTime
	if dtMs <= 0 {
		return nil
	}
	dt := float64(dtMs) / 1000.0
	rttSec := track.RTT / 1000.0
	compensatedDt := dt + rttSec*0.5
	if compensatedDt <= 0.005 {
		return nil
	}
	dx := newX - track.LastX
	dy := newY - track.LastY
	distance := math.Sqrt(dx*dx + dy*dy)
	speed := distance / compensatedDt
	threshold := ac.getEffectiveSpeedThreshold(track)
	teleportThreshold := threshold * 2.5
	if distance > teleportThreshold && dt < 0.2 {
		d := Detection{
			PlayerID:  playerID,
			CheatType: CheatTeleport,
			Details:   fmt.Sprintf("teleport dist=%.2f dt=%.3fs threshold=%.2f", distance, dt, teleportThreshold),
			Severity:  math.Min(1.0, distance/(teleportThreshold*2.0)),
			Timestamp: timestamp,
		}
		track.detections = append(track.detections, d)
		ac.detections[playerID] = append(ac.detections[playerID], d)
		track.SuspicionScore += d.Severity * 1.5
		return &d
	}
	if speed > threshold {
		ratio := speed / threshold
		severity := math.Min(1.0, (ratio-1.0)*0.5)
		d := Detection{
			PlayerID:  playerID,
			CheatType: CheatSpeedHack,
			Details:   fmt.Sprintf("speed=%.2f dt=%.3fs rtt=%.1fms threshold=%.2f", speed, dt, track.RTT, threshold),
			Severity:  severity,
			Timestamp: timestamp,
		}
		track.detections = append(track.detections, d)
		ac.detections[playerID] = append(ac.detections[playerID], d)
		track.SuspicionScore += severity
		return &d
	}
	return nil
}

func (ac *AntiCheat) CheckTaskCompletion(playerID string, taskType int, taskConfigDuration, elapsedSec, rttMs float64) *Detection {
	if taskType < 0 || taskType >= MaxTaskType {
		return nil
	}
	ac.mu.Lock()
	defer ac.mu.Unlock()
	track := ac.getOrCreateTrack(playerID)
	cfg := ac.taskCfg[taskType]
	rttSec := rttMs / 1000.0
	compensatedElapsed := elapsedSec + rttSec*0.5
	if compensatedElapsed < 0 {
		compensatedElapsed = elapsedSec
	}
	durationThreshold := math.Max(cfg.BaseMinTime, taskConfigDuration*cfg.RatioMinTime)
	durationThreshold = math.Max(durationThreshold, ac.taskMinTime)
	ac.globalStats.mu.Lock()
	if taskType >= 0 && taskType < MaxTaskType {
		ac.globalStats.samples[taskType] = append(ac.globalStats.samples[taskType], elapsedSec)
		if len(ac.globalStats.samples[taskType]) > 10000 {
			ac.globalStats.samples[taskType] = ac.globalStats.samples[taskType][len(ac.globalStats.samples[taskType])-10000:]
		}
		ac.globalStats.computed[taskType] = false
	}
	ac.globalStats.mu.Unlock()
	shouldReportZ := false
	if ac.globalStatsSampleSize(taskType) >= cfg.MinSamples {
		mean, stddev := ac.globalStatsMeanStd(taskType)
		if stddev > 0.01 {
			z := (compensatedElapsed - mean) / stddev
			if z < cfg.ZScoreThreshold {
				shouldReportZ = true
			}
		}
	}
	personalZ := false
	if taskType >= 0 && taskType < MaxTaskType && len(track.taskHistory[taskType]) >= 10 {
		pMean, pStd := computeMeanStd(track.taskHistory[taskType])
		if pStd > 0.01 {
			z := (compensatedElapsed - pMean) / pStd
			if z < cfg.ZScoreThreshold-0.5 {
				personalZ = true
			}
		}
	}
	violation := compensatedElapsed < durationThreshold
	if !violation && !shouldReportZ && !personalZ {
		if taskType >= 0 && taskType < MaxTaskType {
			track.taskHistory[taskType] = append(track.taskHistory[taskType], elapsedSec)
			if len(track.taskHistory[taskType]) > 100 {
				track.taskHistory[taskType] = track.taskHistory[taskType][len(track.taskHistory[taskType])-100:]
			}
		}
		return nil
	}
	severity := 0.0
	reason := ""
	if violation {
		ratio := compensatedElapsed / durationThreshold
		severity = math.Min(1.0, 1.0-ratio*0.8)
		reason = fmt.Sprintf("elapsed=%.2fs<min=%.2fs config=%.1fs rtt=%.1fms", compensatedElapsed, durationThreshold, taskConfigDuration, rttMs)
	} else if shouldReportZ {
		mean, _ := ac.globalStatsMeanStd(taskType)
		severity = 0.7
		reason = fmt.Sprintf("z-score global outlier elapsed=%.2fs mean=%.2fs", compensatedElapsed, mean)
	} else if personalZ {
		severity = 0.6
		pMean, _ := computeMeanStd(track.taskHistory[taskType])
		reason = fmt.Sprintf("z-score personal outlier elapsed=%.2fs personal=%.2fs", compensatedElapsed, pMean)
	}
	if severity <= 0.01 {
		return nil
	}
	d := Detection{
		PlayerID:  playerID,
		CheatType: CheatInstantTask,
		Details:   fmt.Sprintf("taskType=%d %s", taskType, reason),
		Severity:  severity,
		Timestamp: time.Now().UnixNano() / 1e6,
	}
	track.detections = append(track.detections, d)
	ac.detections[playerID] = append(ac.detections[playerID], d)
	track.SuspicionScore += severity
	return &d
}

func (ac *AntiCheat) globalStatsSampleSize(taskType int) int {
	ac.globalStats.mu.RLock()
	defer ac.globalStats.mu.RUnlock()
	if taskType < 0 || taskType >= MaxTaskType {
		return 0
	}
	return len(ac.globalStats.samples[taskType])
}

func (ac *AntiCheat) globalStatsMeanStd(taskType int) (float64, float64) {
	if taskType < 0 || taskType >= MaxTaskType {
		return 0, 0
	}
	ac.globalStats.mu.Lock()
	defer ac.globalStats.mu.Unlock()
	if ac.globalStats.computed[taskType] {
		return ac.globalStats.mean[taskType], ac.globalStats.stddev[taskType]
	}
	m, sd := computeMeanStd(ac.globalStats.samples[taskType])
	ac.globalStats.mean[taskType] = m
	ac.globalStats.stddev[taskType] = sd
	ac.globalStats.computed[taskType] = true
	return m, sd
}

func computeMeanStd(samples []float64) (float64, float64) {
	n := len(samples)
	if n == 0 {
		return 0, 0
	}
	sorted := make([]float64, n)
	copy(sorted, samples)
	sort.Float64s(sorted)
	lo := n / 20
	hi := n - n/20
	trimmed := sorted[lo:hi]
	if len(trimmed) == 0 {
		trimmed = samples
	}
	sum := 0.0
	for _, x := range trimmed {
		sum += x
	}
	mean := sum / float64(len(trimmed))
	varSum := 0.0
	for _, x := range trimmed {
		d := x - mean
		varSum += d * d
	}
	stddev := math.Sqrt(varSum / float64(len(trimmed)))
	return mean, stddev
}

func (ac *AntiCheat) CheckKillRange(killerX, killerY, victimX, victimY float64, rttMs ...float64) *Detection {
	dx := killerX - victimX
	dy := killerY - victimY
	dist := math.Sqrt(dx*dx + dy*dy)
	effectiveRange := ac.killMaxRange
	if len(rttMs) > 0 {
		rttSec := rttMs[0] / 1000.0
		maxSpeed := 3.0
		effectiveRange = ac.killMaxRange + rttSec*maxSpeed*1.5
	}
	if dist > effectiveRange {
		return &Detection{
			CheatType: CheatKillRange,
			Details:   fmt.Sprintf("dist=%.2f range=%.2f effective=%.2f rtt=%.1f", dist, ac.killMaxRange, effectiveRange, rttMs),
			Severity:  math.Min(1.0, (dist-effectiveRange)/(ac.killMaxRange*2.0)+0.5),
			Timestamp: time.Now().UnixNano() / 1e6,
		}
	}
	return nil
}

func (ac *AntiCheat) CheckTeleport(playerID string, newX, newY float64, timestamp int64) *Detection {
	return ac.CheckSpeed(playerID, newX, newY, timestamp)
}

func (ac *AntiCheat) GetDetections(playerID string) []Detection {
	ac.mu.RLock()
	defer ac.mu.RUnlock()
	d, ok := ac.detections[playerID]
	if !ok {
		return nil
	}
	out := make([]Detection, len(d))
	copy(out, d)
	return out
}

func (ac *AntiCheat) GetSuspicionScore(playerID string) float64 {
	ac.mu.RLock()
	defer ac.mu.RUnlock()
	if t, ok := ac.playerStates[playerID]; ok {
		return t.SuspicionScore
	}
	return 0
}

func (ac *AntiCheat) ShouldReport(playerID string) bool {
	return ac.GetSuspicionScore(playerID) >= ac.reportThreshold
}

func (ac *AntiCheat) ClearPlayer(playerID string) {
	ac.mu.Lock()
	defer ac.mu.Unlock()
	delete(ac.detections, playerID)
	delete(ac.playerStates, playerID)
}

func (ac *AntiCheat) GetTaskGlobalStats(taskType int) (sampleSize int, mean, stddev float64) {
	if taskType < 0 || taskType >= MaxTaskType {
		return 0, 0, 0
	}
	ac.globalStats.mu.RLock()
	defer ac.globalStats.mu.RUnlock()
	sampleSize = len(ac.globalStats.samples[taskType])
	if !ac.globalStats.computed[taskType] && sampleSize >= 2 {
		ac.globalStats.mu.RUnlock()
		m, sd := ac.globalStatsMeanStd(taskType)
		return sampleSize, m, sd
	}
	mean = ac.globalStats.mean[taskType]
	stddev = ac.globalStats.stddev[taskType]
	return
}
