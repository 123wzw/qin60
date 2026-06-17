package room

import (
	"sync"

	"github.com/google/uuid"

	"amongus-server/pkg/skill"
)

type RoomInfo struct {
	ID            string
	PlayerCount   int
	MaxPlayers    int
	Phase         uint8
	MapName       string
	ImpostorCount int
}

type RoomManager struct {
	Mu                sync.RWMutex
	rooms             map[string]*Room
	playerRooms       map[string]string
	DefaultSkillTable *skill.SkillConfigTable
	DefaultSpecSpeed  float64
}

func NewRoomManager() *RoomManager {
	return &RoomManager{
		rooms:            make(map[string]*Room),
		playerRooms:      make(map[string]string),
		DefaultSpecSpeed: 5.0,
	}
}

func (rm *RoomManager) CreateRoom(maxPlayers, impostorCount int) *Room {
	rm.Mu.Lock()
	defer rm.Mu.Unlock()
	if maxPlayers <= 0 {
		maxPlayers = 10
	}
	if impostorCount <= 0 {
		impostorCount = 2
	}
	roomID := uuid.New().String()
	r := NewRoom(roomID, maxPlayers, impostorCount)
	if rm.DefaultSkillTable != nil {
		r.SkillManager = skill.NewManager(rm.DefaultSkillTable)
	}
	if rm.DefaultSpecSpeed > 0 {
		r.SpectatorSpeed = rm.DefaultSpecSpeed
	}
	rm.rooms[roomID] = r
	return r
}

func (rm *RoomManager) JoinRoom(roomID, playerID string, player *Player) error {
	rm.Mu.Lock()
	defer rm.Mu.Unlock()
	r, ok := rm.rooms[roomID]
	if !ok {
		return ErrRoomNotFound
	}
	if err := r.AddPlayer(player); err != nil {
		return err
	}
	rm.playerRooms[playerID] = roomID
	return nil
}

func (rm *RoomManager) LeaveRoom(playerID string) error {
	rm.Mu.Lock()
	defer rm.Mu.Unlock()
	roomID, ok := rm.playerRooms[playerID]
	if !ok {
		return nil
	}
	r, ok := rm.rooms[roomID]
	if !ok {
		delete(rm.playerRooms, playerID)
		return nil
	}
	r.RemovePlayer(playerID)
	delete(rm.playerRooms, playerID)
	r.Mu.RLock()
	if len(r.Players) == 0 {
		delete(rm.rooms, roomID)
	}
	r.Mu.RUnlock()
	return nil
}

func (rm *RoomManager) GetRoom(roomID string) *Room {
	rm.Mu.RLock()
	defer rm.Mu.RUnlock()
	return rm.rooms[roomID]
}

func (rm *RoomManager) GetPlayerRoom(playerID string) *Room {
	rm.Mu.RLock()
	roomID, ok := rm.playerRooms[playerID]
	rm.Mu.RUnlock()
	if !ok {
		return nil
	}
	return rm.GetRoom(roomID)
}

func (rm *RoomManager) ListRooms() []*RoomInfo {
	rm.Mu.RLock()
	defer rm.Mu.RUnlock()
	result := make([]*RoomInfo, 0, len(rm.rooms))
	for _, r := range rm.rooms {
		r.Mu.RLock()
		result = append(result, &RoomInfo{
			ID:            r.ID,
			PlayerCount:   len(r.Players),
			MaxPlayers:    r.MaxPlayers,
			Phase:         r.Phase,
			MapName:       r.MapName,
			ImpostorCount: r.ImpostorCount,
		})
		r.Mu.RUnlock()
	}
	return result
}

func (rm *RoomManager) GetAllRooms() []*Room {
	rm.Mu.RLock()
	defer rm.Mu.RUnlock()
	result := make([]*Room, 0, len(rm.rooms))
	for _, r := range rm.rooms {
		result = append(result, r)
	}
	return result
}

var ErrRoomNotFound = &RoomError{msg: "room not found"}

type RoomError struct {
	msg string
}

func (e *RoomError) Error() string { return e.msg }
