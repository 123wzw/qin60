package network

import (
	"sync"
	"time"

	"github.com/xtaci/kcp-go"
)

type Session struct {
	mu           sync.Mutex
	ID           string
	Conn         *kcp.UDPSession
	LastAck      int64
	LastRecvTime int64
	SendSeq      uint32
	RecvSeq      uint32
	RemoteAddr   string
	Connected    bool
	RTT          *RTTTracker
}

type SessionManager struct {
	sessions map[string]*Session
	mu       sync.RWMutex
}

func NewSessionManager() *SessionManager {
	return &SessionManager{
		sessions: make(map[string]*Session),
	}
}

func (sm *SessionManager) Add(s *Session) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	if s.RTT == nil {
		s.RTT = NewRTTTracker(32)
	}
	sm.sessions[s.ID] = s
}

func (sm *SessionManager) Remove(playerID string) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	delete(sm.sessions, playerID)
}

func (sm *SessionManager) Get(playerID string) (*Session, bool) {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	s, ok := sm.sessions[playerID]
	return s, ok
}

func (sm *SessionManager) GetAll() []*Session {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	result := make([]*Session, 0, len(sm.sessions))
	for _, s := range sm.sessions {
		result = append(result, s)
	}
	return result
}

func (sm *SessionManager) Count() int {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	return len(sm.sessions)
}

func (sm *SessionManager) UpdateAck(playerID string) {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	if s, ok := sm.sessions[playerID]; ok {
		now := time.Now().UnixNano()
		s.LastAck = now
		s.LastRecvTime = now
	}
}

func (sm *SessionManager) AddRTTSample(playerID string, rttMs float64) {
	sm.mu.RLock()
	s, ok := sm.sessions[playerID]
	sm.mu.RUnlock()
	if ok && s.RTT != nil {
		s.RTT.AddSample(rttMs)
	}
}

func (sm *SessionManager) GetRTT(playerID string) (float64, bool) {
	sm.mu.RLock()
	s, ok := sm.sessions[playerID]
	sm.mu.RUnlock()
	if !ok || s.RTT == nil {
		return 0, false
	}
	return s.RTT.Smoothed(), true
}

func (sm *SessionManager) GetJitter(playerID string) (float64, bool) {
	sm.mu.RLock()
	s, ok := sm.sessions[playerID]
	sm.mu.RUnlock()
	if !ok || s.RTT == nil {
		return 0, false
	}
	return s.RTT.Jitter(), true
}

func (sm *SessionManager) CleanStale(timeout time.Duration) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	now := time.Now().UnixNano()
	for id, s := range sm.sessions {
		if time.Duration(now-s.LastAck) > timeout {
			s.Conn.Close()
			s.Connected = false
			delete(sm.sessions, id)
		}
	}
}
