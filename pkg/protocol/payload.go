package protocol

import (
	"bytes"
	"encoding/binary"
	"errors"
)

var ErrInvalidMessage = errors.New("invalid message")

type JoinPayload struct {
	PlayerName string
	RoomID     string
}

func (p *JoinPayload) MarshalBinary() ([]byte, error) {
	buf := new(bytes.Buffer)
	name := []byte(p.PlayerName)
	binary.Write(buf, binary.BigEndian, uint16(len(name)))
	buf.Write(name)
	room := []byte(p.RoomID)
	binary.Write(buf, binary.BigEndian, uint16(len(room)))
	buf.Write(room)
	return buf.Bytes(), nil
}

func (p *JoinPayload) UnmarshalBinary(data []byte) error {
	buf := bytes.NewReader(data)
	var nameLen uint16
	binary.Read(buf, binary.BigEndian, &nameLen)
	name := make([]byte, nameLen)
	buf.Read(name)
	p.PlayerName = string(name)
	var roomLen uint16
	binary.Read(buf, binary.BigEndian, &roomLen)
	room := make([]byte, roomLen)
	buf.Read(room)
	p.RoomID = string(room)
	return nil
}

type InputPayload struct {
	X               float32
	Y               float32
	Action          uint8
	ClientTimestamp uint64
	ClientFrame     uint32
}

func (p *InputPayload) MarshalBinary() ([]byte, error) {
	buf := new(bytes.Buffer)
	binary.Write(buf, binary.BigEndian, p.X)
	binary.Write(buf, binary.BigEndian, p.Y)
	binary.Write(buf, binary.BigEndian, p.Action)
	binary.Write(buf, binary.BigEndian, p.ClientTimestamp)
	binary.Write(buf, binary.BigEndian, p.ClientFrame)
	return buf.Bytes(), nil
}

func (p *InputPayload) UnmarshalBinary(data []byte) error {
	buf := bytes.NewReader(data)
	binary.Read(buf, binary.BigEndian, &p.X)
	binary.Read(buf, binary.BigEndian, &p.Y)
	if err := binary.Read(buf, binary.BigEndian, &p.Action); err != nil {
		return err
	}
	if buf.Len() >= 12 {
		binary.Read(buf, binary.BigEndian, &p.ClientTimestamp)
		binary.Read(buf, binary.BigEndian, &p.ClientFrame)
	}
	return nil
}

type TaskActionPayload struct {
	TaskID       string
	ActionType   uint8
	ProgressData []byte
}

func (p *TaskActionPayload) MarshalBinary() ([]byte, error) {
	buf := new(bytes.Buffer)
	tid := []byte(p.TaskID)
	binary.Write(buf, binary.BigEndian, uint16(len(tid)))
	buf.Write(tid)
	binary.Write(buf, binary.BigEndian, p.ActionType)
	binary.Write(buf, binary.BigEndian, uint16(len(p.ProgressData)))
	buf.Write(p.ProgressData)
	return buf.Bytes(), nil
}

func (p *TaskActionPayload) UnmarshalBinary(data []byte) error {
	buf := bytes.NewReader(data)
	var tidLen uint16
	binary.Read(buf, binary.BigEndian, &tidLen)
	tid := make([]byte, tidLen)
	buf.Read(tid)
	p.TaskID = string(tid)
	binary.Read(buf, binary.BigEndian, &p.ActionType)
	var pdLen uint16
	binary.Read(buf, binary.BigEndian, &pdLen)
	p.ProgressData = make([]byte, pdLen)
	if pdLen > 0 {
		buf.Read(p.ProgressData)
	}
	return nil
}

type PlayerState struct {
	ID          string
	X           float32
	Y           float32
	Direction   uint8
	IsAlive     bool
	Role        uint8
	Speed       float32
	SkillID     uint8
	IsSpectator bool
}

func (p *PlayerState) MarshalBinary() ([]byte, error) {
	buf := new(bytes.Buffer)
	id := []byte(p.ID)
	binary.Write(buf, binary.BigEndian, uint16(len(id)))
	buf.Write(id)
	binary.Write(buf, binary.BigEndian, p.X)
	binary.Write(buf, binary.BigEndian, p.Y)
	binary.Write(buf, binary.BigEndian, p.Direction)
	var alive uint8
	if p.IsAlive {
		alive = 1
	}
	binary.Write(buf, binary.BigEndian, alive)
	binary.Write(buf, binary.BigEndian, p.Role)
	binary.Write(buf, binary.BigEndian, p.Speed)
	binary.Write(buf, binary.BigEndian, p.SkillID)
	var spec uint8
	if p.IsSpectator {
		spec = 1
	}
	binary.Write(buf, binary.BigEndian, spec)
	return buf.Bytes(), nil
}

func (p *PlayerState) UnmarshalBinary(data []byte) error {
	buf := bytes.NewReader(data)
	var idLen uint16
	binary.Read(buf, binary.BigEndian, &idLen)
	id := make([]byte, idLen)
	buf.Read(id)
	p.ID = string(id)
	binary.Read(buf, binary.BigEndian, &p.X)
	binary.Read(buf, binary.BigEndian, &p.Y)
	binary.Read(buf, binary.BigEndian, &p.Direction)
	var alive uint8
	binary.Read(buf, binary.BigEndian, &alive)
	p.IsAlive = alive == 1
	binary.Read(buf, binary.BigEndian, &p.Role)
	if err := binary.Read(buf, binary.BigEndian, &p.Speed); err != nil {
		return err
	}
	if buf.Len() >= 2 {
		binary.Read(buf, binary.BigEndian, &p.SkillID)
		var spec uint8
		binary.Read(buf, binary.BigEndian, &spec)
		p.IsSpectator = spec == 1
	}
	return nil
}

type TaskState struct {
	TaskID   string
	Status   uint8
	Progress float32
}

func (p *TaskState) MarshalBinary() ([]byte, error) {
	buf := new(bytes.Buffer)
	tid := []byte(p.TaskID)
	binary.Write(buf, binary.BigEndian, uint16(len(tid)))
	buf.Write(tid)
	binary.Write(buf, binary.BigEndian, p.Status)
	binary.Write(buf, binary.BigEndian, p.Progress)
	return buf.Bytes(), nil
}

func (p *TaskState) UnmarshalBinary(data []byte) error {
	buf := bytes.NewReader(data)
	var tidLen uint16
	binary.Read(buf, binary.BigEndian, &tidLen)
	tid := make([]byte, tidLen)
	buf.Read(tid)
	p.TaskID = string(tid)
	binary.Read(buf, binary.BigEndian, &p.Status)
	return binary.Read(buf, binary.BigEndian, &p.Progress)
}

type SabotageState struct {
	IsActive      bool
	SabotageType  uint8
	TargetRoom    string
	TimeRemaining float32
}

func (p *SabotageState) MarshalBinary() ([]byte, error) {
	buf := new(bytes.Buffer)
	var active uint8
	if p.IsActive {
		active = 1
	}
	binary.Write(buf, binary.BigEndian, active)
	binary.Write(buf, binary.BigEndian, p.SabotageType)
	room := []byte(p.TargetRoom)
	binary.Write(buf, binary.BigEndian, uint16(len(room)))
	buf.Write(room)
	binary.Write(buf, binary.BigEndian, p.TimeRemaining)
	return buf.Bytes(), nil
}

func (p *SabotageState) UnmarshalBinary(data []byte) error {
	buf := bytes.NewReader(data)
	var active uint8
	binary.Read(buf, binary.BigEndian, &active)
	p.IsActive = active == 1
	binary.Read(buf, binary.BigEndian, &p.SabotageType)
	var roomLen uint16
	binary.Read(buf, binary.BigEndian, &roomLen)
	room := make([]byte, roomLen)
	buf.Read(room)
	p.TargetRoom = string(room)
	return binary.Read(buf, binary.BigEndian, &p.TimeRemaining)
}

type SnapshotPayload struct {
	FrameNum        uint32
	ServerTimestamp uint64
	Players         []PlayerState
	Tasks           []TaskState
	SabotageState   SabotageState
	GamePhase       uint8
}

func (p *SnapshotPayload) MarshalBinary() ([]byte, error) {
	buf := new(bytes.Buffer)
	binary.Write(buf, binary.BigEndian, p.FrameNum)
	binary.Write(buf, binary.BigEndian, p.ServerTimestamp)
	binary.Write(buf, binary.BigEndian, uint16(len(p.Players)))
	for i := range p.Players {
		data, err := p.Players[i].MarshalBinary()
		if err != nil {
			return nil, err
		}
		binary.Write(buf, binary.BigEndian, uint16(len(data)))
		buf.Write(data)
	}
	binary.Write(buf, binary.BigEndian, uint16(len(p.Tasks)))
	for i := range p.Tasks {
		data, err := p.Tasks[i].MarshalBinary()
		if err != nil {
			return nil, err
		}
		binary.Write(buf, binary.BigEndian, uint16(len(data)))
		buf.Write(data)
	}
	sabData, err := p.SabotageState.MarshalBinary()
	if err != nil {
		return nil, err
	}
	binary.Write(buf, binary.BigEndian, uint16(len(sabData)))
	buf.Write(sabData)
	binary.Write(buf, binary.BigEndian, p.GamePhase)
	return buf.Bytes(), nil
}

func (p *SnapshotPayload) UnmarshalBinary(data []byte) error {
	buf := bytes.NewReader(data)
	binary.Read(buf, binary.BigEndian, &p.FrameNum)
	binary.Read(buf, binary.BigEndian, &p.ServerTimestamp)
	var playerCount uint16
	binary.Read(buf, binary.BigEndian, &playerCount)
	p.Players = make([]PlayerState, playerCount)
	for i := uint16(0); i < playerCount; i++ {
		var sz uint16
		binary.Read(buf, binary.BigEndian, &sz)
		pData := make([]byte, sz)
		buf.Read(pData)
		p.Players[i].UnmarshalBinary(pData)
	}
	var taskCount uint16
	binary.Read(buf, binary.BigEndian, &taskCount)
	p.Tasks = make([]TaskState, taskCount)
	for i := uint16(0); i < taskCount; i++ {
		var sz uint16
		binary.Read(buf, binary.BigEndian, &sz)
		tData := make([]byte, sz)
		buf.Read(tData)
		p.Tasks[i].UnmarshalBinary(tData)
	}
	var sabSz uint16
	binary.Read(buf, binary.BigEndian, &sabSz)
	sabData := make([]byte, sabSz)
	buf.Read(sabData)
	p.SabotageState.UnmarshalBinary(sabData)
	return binary.Read(buf, binary.BigEndian, &p.GamePhase)
}

type KillPayload struct {
	TargetID string
}

func (p *KillPayload) MarshalBinary() ([]byte, error) {
	buf := new(bytes.Buffer)
	tid := []byte(p.TargetID)
	binary.Write(buf, binary.BigEndian, uint16(len(tid)))
	buf.Write(tid)
	return buf.Bytes(), nil
}

func (p *KillPayload) UnmarshalBinary(data []byte) error {
	buf := bytes.NewReader(data)
	var tidLen uint16
	binary.Read(buf, binary.BigEndian, &tidLen)
	tid := make([]byte, tidLen)
	buf.Read(tid)
	p.TargetID = string(tid)
	return nil
}

type VotePayload struct {
	TargetID string
}

func (p *VotePayload) MarshalBinary() ([]byte, error) {
	buf := new(bytes.Buffer)
	tid := []byte(p.TargetID)
	binary.Write(buf, binary.BigEndian, uint16(len(tid)))
	buf.Write(tid)
	return buf.Bytes(), nil
}

func (p *VotePayload) UnmarshalBinary(data []byte) error {
	buf := bytes.NewReader(data)
	var tidLen uint16
	binary.Read(buf, binary.BigEndian, &tidLen)
	tid := make([]byte, tidLen)
	buf.Read(tid)
	p.TargetID = string(tid)
	return nil
}

type ReportPayload struct {
	BodyID string
	X      float32
	Y      float32
}

func (p *ReportPayload) MarshalBinary() ([]byte, error) {
	buf := new(bytes.Buffer)
	bid := []byte(p.BodyID)
	binary.Write(buf, binary.BigEndian, uint16(len(bid)))
	buf.Write(bid)
	binary.Write(buf, binary.BigEndian, p.X)
	binary.Write(buf, binary.BigEndian, p.Y)
	return buf.Bytes(), nil
}

func (p *ReportPayload) UnmarshalBinary(data []byte) error {
	buf := bytes.NewReader(data)
	var bidLen uint16
	binary.Read(buf, binary.BigEndian, &bidLen)
	bid := make([]byte, bidLen)
	buf.Read(bid)
	p.BodyID = string(bid)
	binary.Read(buf, binary.BigEndian, &p.X)
	return binary.Read(buf, binary.BigEndian, &p.Y)
}

type PingPayload struct {
	ClientTimestamp uint64
	Sequence        uint32
}

func (p *PingPayload) MarshalBinary() ([]byte, error) {
	buf := new(bytes.Buffer)
	binary.Write(buf, binary.BigEndian, p.ClientTimestamp)
	binary.Write(buf, binary.BigEndian, p.Sequence)
	return buf.Bytes(), nil
}

func (p *PingPayload) UnmarshalBinary(data []byte) error {
	buf := bytes.NewReader(data)
	binary.Read(buf, binary.BigEndian, &p.ClientTimestamp)
	return binary.Read(buf, binary.BigEndian, &p.Sequence)
}

type PongPayload struct {
	ClientTimestamp uint64
	ServerTimestamp uint64
	Sequence        uint32
}

func (p *PongPayload) MarshalBinary() ([]byte, error) {
	buf := new(bytes.Buffer)
	binary.Write(buf, binary.BigEndian, p.ClientTimestamp)
	binary.Write(buf, binary.BigEndian, p.ServerTimestamp)
	binary.Write(buf, binary.BigEndian, p.Sequence)
	return buf.Bytes(), nil
}

func (p *PongPayload) UnmarshalBinary(data []byte) error {
	buf := bytes.NewReader(data)
	binary.Read(buf, binary.BigEndian, &p.ClientTimestamp)
	binary.Read(buf, binary.BigEndian, &p.ServerTimestamp)
	return binary.Read(buf, binary.BigEndian, &p.Sequence)
}

type SkillSelectPayload struct {
	SkillID uint8
}

func (p *SkillSelectPayload) MarshalBinary() ([]byte, error) {
	buf := new(bytes.Buffer)
	binary.Write(buf, binary.BigEndian, p.SkillID)
	return buf.Bytes(), nil
}

func (p *SkillSelectPayload) UnmarshalBinary(data []byte) error {
	buf := bytes.NewReader(data)
	return binary.Read(buf, binary.BigEndian, &p.SkillID)
}

type SkillActivatePayload struct {
	SkillID uint8
}

func (p *SkillActivatePayload) MarshalBinary() ([]byte, error) {
	buf := new(bytes.Buffer)
	binary.Write(buf, binary.BigEndian, p.SkillID)
	return buf.Bytes(), nil
}

func (p *SkillActivatePayload) UnmarshalBinary(data []byte) error {
	buf := bytes.NewReader(data)
	return binary.Read(buf, binary.BigEndian, &p.SkillID)
}

type SkillStatePayload struct {
	PlayerID      string
	SkillID       uint8
	IsActive      bool
	CooldownLeft  float32
	DurationLeft  float32
	ChargesLeft   uint8
}

func (p *SkillStatePayload) MarshalBinary() ([]byte, error) {
	buf := new(bytes.Buffer)
	pid := []byte(p.PlayerID)
	binary.Write(buf, binary.BigEndian, uint16(len(pid)))
	buf.Write(pid)
	binary.Write(buf, binary.BigEndian, p.SkillID)
	var active uint8
	if p.IsActive {
		active = 1
	}
	binary.Write(buf, binary.BigEndian, active)
	binary.Write(buf, binary.BigEndian, p.CooldownLeft)
	binary.Write(buf, binary.BigEndian, p.DurationLeft)
	binary.Write(buf, binary.BigEndian, p.ChargesLeft)
	return buf.Bytes(), nil
}

func (p *SkillStatePayload) UnmarshalBinary(data []byte) error {
	buf := bytes.NewReader(data)
	var pidLen uint16
	binary.Read(buf, binary.BigEndian, &pidLen)
	pid := make([]byte, pidLen)
	buf.Read(pid)
	p.PlayerID = string(pid)
	binary.Read(buf, binary.BigEndian, &p.SkillID)
	var active uint8
	binary.Read(buf, binary.BigEndian, &active)
	p.IsActive = active == 1
	binary.Read(buf, binary.BigEndian, &p.CooldownLeft)
	binary.Read(buf, binary.BigEndian, &p.DurationLeft)
	return binary.Read(buf, binary.BigEndian, &p.ChargesLeft)
}

type SpectateJoinPayload struct {
	RoomID string
}

func (p *SpectateJoinPayload) MarshalBinary() ([]byte, error) {
	buf := new(bytes.Buffer)
	rid := []byte(p.RoomID)
	binary.Write(buf, binary.BigEndian, uint16(len(rid)))
	buf.Write(rid)
	return buf.Bytes(), nil
}

func (p *SpectateJoinPayload) UnmarshalBinary(data []byte) error {
	buf := bytes.NewReader(data)
	var ridLen uint16
	binary.Read(buf, binary.BigEndian, &ridLen)
	rid := make([]byte, ridLen)
	buf.Read(rid)
	p.RoomID = string(rid)
	return nil
}

type SpectateInputPayload struct {
	X float32
	Y float32
}

func (p *SpectateInputPayload) MarshalBinary() ([]byte, error) {
	buf := new(bytes.Buffer)
	binary.Write(buf, binary.BigEndian, p.X)
	binary.Write(buf, binary.BigEndian, p.Y)
	return buf.Bytes(), nil
}

func (p *SpectateInputPayload) UnmarshalBinary(data []byte) error {
	buf := bytes.NewReader(data)
	binary.Read(buf, binary.BigEndian, &p.X)
	return binary.Read(buf, binary.BigEndian, &p.Y)
}

type SpectateStatePayload struct {
	Timestamp    uint64
	FrameNum     uint32
	Players      []PlayerState
	Tasks        []TaskState
	SabotageState SabotageState
	GamePhase    uint8
}

func (p *SpectateStatePayload) MarshalBinary() ([]byte, error) {
	buf := new(bytes.Buffer)
	binary.Write(buf, binary.BigEndian, p.Timestamp)
	binary.Write(buf, binary.BigEndian, p.FrameNum)
	binary.Write(buf, binary.BigEndian, uint16(len(p.Players)))
	for i := range p.Players {
		data, err := p.Players[i].MarshalBinary()
		if err != nil {
			return nil, err
		}
		binary.Write(buf, binary.BigEndian, uint16(len(data)))
		buf.Write(data)
	}
	binary.Write(buf, binary.BigEndian, uint16(len(p.Tasks)))
	for i := range p.Tasks {
		data, err := p.Tasks[i].MarshalBinary()
		if err != nil {
			return nil, err
		}
		binary.Write(buf, binary.BigEndian, uint16(len(data)))
		buf.Write(data)
	}
	sabData, err := p.SabotageState.MarshalBinary()
	if err != nil {
		return nil, err
	}
	binary.Write(buf, binary.BigEndian, uint16(len(sabData)))
	buf.Write(sabData)
	binary.Write(buf, binary.BigEndian, p.GamePhase)
	return buf.Bytes(), nil
}

func (p *SpectateStatePayload) UnmarshalBinary(data []byte) error {
	buf := bytes.NewReader(data)
	binary.Read(buf, binary.BigEndian, &p.Timestamp)
	binary.Read(buf, binary.BigEndian, &p.FrameNum)
	var pCount uint16
	binary.Read(buf, binary.BigEndian, &pCount)
	p.Players = make([]PlayerState, pCount)
	for i := uint16(0); i < pCount; i++ {
		var sz uint16
		binary.Read(buf, binary.BigEndian, &sz)
		pd := make([]byte, sz)
		buf.Read(pd)
		p.Players[i].UnmarshalBinary(pd)
	}
	var tCount uint16
	binary.Read(buf, binary.BigEndian, &tCount)
	p.Tasks = make([]TaskState, tCount)
	for i := uint16(0); i < tCount; i++ {
		var sz uint16
		binary.Read(buf, binary.BigEndian, &sz)
		td := make([]byte, sz)
		buf.Read(td)
		p.Tasks[i].UnmarshalBinary(td)
	}
	var sabSz uint16
	binary.Read(buf, binary.BigEndian, &sabSz)
	sabData := make([]byte, sabSz)
	buf.Read(sabData)
	p.SabotageState.UnmarshalBinary(sabData)
	return binary.Read(buf, binary.BigEndian, &p.GamePhase)
}
