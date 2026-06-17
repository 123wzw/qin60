package network

import (
	"context"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/xtaci/kcp-go"

	"amongus-server/pkg/protocol"
)

type Server struct {
	listener     *kcp.Listener
	connections  map[string]*kcp.UDPSession
	onMessage    func(*protocol.Message)
	onConnect    func(string)
	onDisconnect func(string)
	mu           sync.RWMutex
	ctx          context.Context
	cancel       context.CancelFunc
	sessions     *SessionManager
	addr         string
}

func NewServer(addr string) *Server {
	ctx, cancel := context.WithCancel(context.Background())
	return &Server{
		connections: make(map[string]*kcp.UDPSession),
		ctx:        ctx,
		cancel:     cancel,
		sessions:   NewSessionManager(),
		addr:       addr,
	}
}

func (s *Server) Start() error {
	ln, err := kcp.ListenWithOptions(s.addr, nil, 10, 3)
	if err != nil {
		return fmt.Errorf("kcp listen failed: %w", err)
	}
	s.listener = ln
	go s.acceptLoop()
	return nil
}

func (s *Server) acceptLoop() {
	for {
		select {
		case <-s.ctx.Done():
			return
		default:
		}
		conn, err := s.listener.AcceptKCP()
		if err != nil {
			select {
			case <-s.ctx.Done():
				return
			default:
				continue
			}
		}
		conn.SetWindowSize(1024, 1024)
		conn.SetNoDelay(1, 10, 2, 1)

		playerID := uuid.New().String()
		remoteAddr := conn.RemoteAddr().String()

		s.mu.Lock()
		s.connections[playerID] = conn
		s.mu.Unlock()

		session := &Session{
			ID:         playerID,
			Conn:       conn,
			LastAck:    time.Now().UnixNano(),
			SendSeq:    0,
			RecvSeq:    0,
			RemoteAddr: remoteAddr,
			Connected:  true,
		}
		s.sessions.Add(session)

		if s.onConnect != nil {
			go s.onConnect(playerID)
		}
		go s.readLoop(conn, playerID)
	}
}

func (s *Server) Send(playerID string, msg *protocol.Message) error {
	s.mu.RLock()
	conn, ok := s.connections[playerID]
	s.mu.RUnlock()
	if !ok {
		return fmt.Errorf("player %s not found", playerID)
	}
	session, ok := s.sessions.Get(playerID)
	if ok {
		session.mu.Lock()
		msg.Seq = session.SendSeq
		session.SendSeq++
		session.mu.Unlock()
	}
	data, err := msg.Marshal()
	if err != nil {
		return err
	}
	_, err = conn.Write(data)
	return err
}

func (s *Server) Broadcast(msg *protocol.Message, exclude ...string) {
	excludeMap := make(map[string]bool, len(exclude))
	for _, id := range exclude {
		excludeMap[id] = true
	}
	s.mu.RLock()
	players := make([]string, 0, len(s.connections))
	for id := range s.connections {
		if !excludeMap[id] {
			players = append(players, id)
		}
	}
	s.mu.RUnlock()
	for _, id := range players {
		s.Send(id, msg)
	}
}

func (s *Server) SetOnMessage(fn func(*protocol.Message)) {
	s.onMessage = fn
}

func (s *Server) SetOnConnect(fn func(string)) {
	s.onConnect = fn
}

func (s *Server) SetOnDisconnect(fn func(string)) {
	s.onDisconnect = fn
}

func (s *Server) Close() error {
	s.cancel()
	if s.listener != nil {
		s.listener.Close()
	}
	s.mu.Lock()
	for id, conn := range s.connections {
		conn.Close()
		delete(s.connections, id)
	}
	s.mu.Unlock()
	return nil
}

func (s *Server) Addr() net.Addr {
	if s.listener == nil {
		return nil
	}
	return s.listener.Addr()
}

func (s *Server) GetSessionManager() *SessionManager {
	return s.sessions
}

func (s *Server) GetRTT(playerID string) (float64, bool) {
	return s.sessions.GetRTT(playerID)
}

func (s *Server) GetJitter(playerID string) (float64, bool) {
	return s.sessions.GetJitter(playerID)
}

func (s *Server) AddRTTSample(playerID string, rttMs float64) {
	s.sessions.AddRTTSample(playerID, rttMs)
}

func (s *Server) readLoop(conn *kcp.UDPSession, playerID string) {
	defer func() {
		s.mu.Lock()
		delete(s.connections, playerID)
		s.mu.Unlock()
		s.sessions.Remove(playerID)
		conn.Close()
		if s.onDisconnect != nil {
			s.onDisconnect(playerID)
		}
	}()

	buf := make([]byte, 4096)
	for {
		select {
		case <-s.ctx.Done():
			return
		default:
		}
		n, err := conn.Read(buf)
		if err != nil {
			return
		}
		s.sessions.UpdateAck(playerID)
		msg := &protocol.Message{}
		if err := msg.Unmarshal(buf[:n]); err != nil {
			continue
		}
		session, ok := s.sessions.Get(playerID)
		if ok && msg.Seq > session.RecvSeq {
			session.RecvSeq = msg.Seq
		}
		msg.PlayerID = playerID
		if s.onMessage != nil {
			s.onMessage(msg)
		}
	}
}
