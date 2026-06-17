package match

import (
	"math"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"
)

type MatchPreferences struct {
	MaxPlayers int
	MapName    string
}

type QueueEntry struct {
	PlayerID   string
	MMR        int
	EnterTime  int64
	Preferences MatchPreferences
}

type MatchResult struct {
	RoomID  string
	Players []QueueEntry
}

type MatchmakingQueue struct {
	entries map[string]*QueueEntry
	mu      sync.RWMutex
}

func NewMatchmakingQueue() *MatchmakingQueue {
	return &MatchmakingQueue{
		entries: make(map[string]*QueueEntry),
	}
}

func (q *MatchmakingQueue) Enqueue(entry *QueueEntry) error {
	q.mu.Lock()
	defer q.mu.Unlock()

	if _, exists := q.entries[entry.PlayerID]; exists {
		return nil
	}
	entry.EnterTime = time.Now().UnixMilli()
	q.entries[entry.PlayerID] = entry
	return nil
}

func (q *MatchmakingQueue) Dequeue(playerID string) error {
	q.mu.Lock()
	defer q.mu.Unlock()

	delete(q.entries, playerID)
	return nil
}

func (q *MatchmakingQueue) TryMatch() *MatchResult {
	q.mu.Lock()
	defer q.mu.Unlock()

	if len(q.entries) < 8 {
		return nil
	}

	allEntries := make([]*QueueEntry, 0, len(q.entries))
	for _, e := range q.entries {
		allEntries = append(allEntries, e)
	}

	sort.Slice(allEntries, func(i, j int) bool {
		return allEntries[i].MMR < allEntries[j].MMR
	})

	now := time.Now().UnixMilli()

	for i := 0; i < len(allEntries); i++ {
		base := allEntries[i]
		minMMR, maxMMR := calculateMMRRange(base.MMR, now-base.EnterTime)

		group := []*QueueEntry{base}
		for j := i + 1; j < len(allEntries); j++ {
			candidate := allEntries[j]
			if candidate.MMR >= minMMR && candidate.MMR <= maxMMR {
				group = append(group, candidate)
			}
			if len(group) >= 16 {
				break
			}
		}

		if len(group) >= 8 {
			maxPlayers := 16
			if base.Preferences.MaxPlayers > 0 && base.Preferences.MaxPlayers < 16 {
				maxPlayers = base.Preferences.MaxPlayers
			}
			if maxPlayers < 8 {
				maxPlayers = 8
			}

			if len(group) > maxPlayers {
				group = group[:maxPlayers]
			}

			result := &MatchResult{
				RoomID:  uuid.New().String(),
				Players: make([]QueueEntry, len(group)),
			}
			for k, e := range group {
				result.Players[k] = *e
				delete(q.entries, e.PlayerID)
			}
			return result
		}
	}

	return nil
}

func calculateMMRRange(baseMMR int, waitTime int64) (int, int) {
	waitSeconds := waitTime / 1000
	expansion := int(math.Sqrt(float64(waitSeconds))) * 5
	if expansion > 200 {
		expansion = 200
	}
	baseRange := 50
	totalRange := baseRange + expansion
	return baseMMR - totalRange, baseMMR + totalRange
}

func CalculateMMRDelta(winnerMMR, loserMMR int, kFactor float64) int {
	expectedWinner := 1.0 / (1.0 + math.Pow(10, float64(loserMMR-winnerMMR)/400.0))
	delta := kFactor * (1.0 - expectedWinner)
	return int(math.Round(delta))
}

func (q *MatchmakingQueue) GetCurrentQueueSize() int {
	q.mu.RLock()
	defer q.mu.RUnlock()

	return len(q.entries)
}
