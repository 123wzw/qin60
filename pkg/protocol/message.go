package protocol

import (
	"bytes"
	"encoding/binary"
)

type MsgType uint8

const (
	C2SJoin       MsgType = 0x01
	C2SLeave      MsgType = 0x02
	C2SInput      MsgType = 0x03
	C2STaskAction MsgType = 0x04
	C2SReport     MsgType = 0x05
	C2SVote       MsgType = 0x06
	C2SChat       MsgType = 0x07
	C2SKill       MsgType = 0x08
	C2SSabotage   MsgType = 0x09
	C2SReady          MsgType = 0x0A
	C2SPing           MsgType = 0x17
	C2SSkillSelect    MsgType = 0x19
	C2SSkillActivate  MsgType = 0x1A
	C2SSpectateJoin   MsgType = 0x1B
	C2SSpectateInput  MsgType = 0x1C

	S2CJoinAck        MsgType = 0x0B
	S2CSnapshot       MsgType = 0x0C
	S2CPlayerJoin     MsgType = 0x0D
	S2CPlayerLeave    MsgType = 0x0E
	S2CGameStart      MsgType = 0x0F
	S2CGameOver       MsgType = 0x10
	S2CTaskUpdate     MsgType = 0x11
	S2CReport         MsgType = 0x12
	S2CVoteResult     MsgType = 0x13
	S2CChat           MsgType = 0x14
	S2CKillResult     MsgType = 0x15
	S2CSabotageResult MsgType = 0x16
	S2CPong           MsgType = 0x18
	S2CSkillState     MsgType = 0x1D
	S2CSpectateState  MsgType = 0x1E
)

const PlayerIDLen = 32

type Message struct {
	Type     MsgType
	Seq      uint32
	PlayerID string
	Payload  []byte
}

func NewMessage(typ MsgType, playerID string, payload []byte) *Message {
	return &Message{
		Type:     typ,
		Seq:      0,
		PlayerID: playerID,
		Payload:  payload,
	}
}

func (m *Message) Marshal() ([]byte, error) {
	buf := new(bytes.Buffer)
	if err := binary.Write(buf, binary.BigEndian, uint8(m.Type)); err != nil {
		return nil, err
	}
	if err := binary.Write(buf, binary.BigEndian, m.Seq); err != nil {
		return nil, err
	}
	pid := make([]byte, PlayerIDLen)
	copy(pid, []byte(m.PlayerID))
	if _, err := buf.Write(pid); err != nil {
		return nil, err
	}
	if _, err := buf.Write(m.Payload); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (m *Message) Unmarshal(data []byte) error {
	if len(data) < 1+4+PlayerIDLen {
		return ErrInvalidMessage
	}
	buf := bytes.NewReader(data)
	var typ uint8
	if err := binary.Read(buf, binary.BigEndian, &typ); err != nil {
		return err
	}
	m.Type = MsgType(typ)
	if err := binary.Read(buf, binary.BigEndian, &m.Seq); err != nil {
		return err
	}
	pid := make([]byte, PlayerIDLen)
	if _, err := buf.Read(pid); err != nil {
		return err
	}
	m.PlayerID = string(bytes.TrimRight(pid, "\x00"))
	remaining := buf.Len()
	if remaining > 0 {
		m.Payload = make([]byte, remaining)
		if _, err := buf.Read(m.Payload); err != nil {
			return err
		}
	} else {
		m.Payload = nil
	}
	return nil
}
