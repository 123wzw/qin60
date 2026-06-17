package skill

import (
	"sync"
)

const (
	SkillNone       uint8 = 0
	SkillSpeedBoost uint8 = 1
	SkillXrayVision uint8 = 2
	SkillShield     uint8 = 3
	SkillMax        uint8 = 4
)

type SkillConfig struct {
	ID             uint8
	Name           string
	Cooldown       float64
	Duration       float64
	MaxCharges     uint8
	SpeedMultiplier float64
	VisionBonus    float64
	ShieldCount    uint8
}

type SkillConfigTable struct {
	Skills [SkillMax]SkillConfig
}

func DefaultConfigTable() *SkillConfigTable {
	return &SkillConfigTable{
		Skills: [SkillMax]SkillConfig{
			SkillNone: {
				ID:   SkillNone,
				Name: "None",
			},
			SkillSpeedBoost: {
				ID:              SkillSpeedBoost,
				Name:            "SpeedBoost",
				Cooldown:        25.0,
				Duration:        5.0,
				MaxCharges:      3,
				SpeedMultiplier: 2.0,
			},
			SkillXrayVision: {
				ID:          SkillXrayVision,
				Name:        "XrayVision",
				Cooldown:    45.0,
				Duration:    8.0,
				MaxCharges:  2,
				VisionBonus: 5.0,
			},
			SkillShield: {
				ID:          SkillShield,
				Name:        "Shield",
				Cooldown:    60.0,
				Duration:    0,
				MaxCharges:  1,
				ShieldCount: 1,
			},
		},
	}
}

type SkillInstance struct {
	ID            uint8
	Active        bool
	CooldownLeft  float64
	DurationLeft  float64
	ChargesLeft   uint8
	ShieldCharges uint8
}

func NewInstance(cfg SkillConfig) *SkillInstance {
	return &SkillInstance{
		ID:            cfg.ID,
		Active:        false,
		CooldownLeft:  0,
		DurationLeft:  0,
		ChargesLeft:   cfg.MaxCharges,
		ShieldCharges: cfg.ShieldCount,
	}
}

type SkillManager struct {
	mu       sync.RWMutex
	configs  *SkillConfigTable
	skills   map[string]*SkillInstance
}

func NewManager(cfgs *SkillConfigTable) *SkillManager {
	if cfgs == nil {
		cfgs = DefaultConfigTable()
	}
	return &SkillManager{
		configs: cfgs,
		skills:  make(map[string]*SkillInstance),
	}
}

func (sm *SkillManager) Config(id uint8) SkillConfig {
	if id >= SkillMax {
		return sm.configs.Skills[SkillNone]
	}
	return sm.configs.Skills[id]
}

func (sm *SkillManager) OverrideConfigs(cfgs [SkillMax]SkillConfig) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	for i := uint8(0); i < SkillMax; i++ {
		if cfgs[i].ID == i && cfgs[i].Name != "" {
			sm.configs.Skills[i] = cfgs[i]
		}
	}
}

func (sm *SkillManager) SelectSkill(playerID string, skillID uint8) bool {
	if skillID == SkillNone || skillID >= SkillMax {
		return false
	}
	sm.mu.Lock()
	defer sm.mu.Unlock()
	cfg := sm.configs.Skills[skillID]
	if cfg.Name == "" {
		return false
	}
	sm.skills[playerID] = NewInstance(cfg)
	return true
}

func (sm *SkillManager) GetPlayerSkill(playerID string) (uint8, *SkillInstance) {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	s, ok := sm.skills[playerID]
	if !ok {
		return SkillNone, nil
	}
	return s.ID, s
}

func (sm *SkillManager) Activate(playerID string) (activated bool, remainingCD float64, charges uint8) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	s, ok := sm.skills[playerID]
	if !ok || s.ID == SkillNone {
		return false, 0, 0
	}
	cfg := sm.configs.Skills[s.ID]
	if s.Active || s.CooldownLeft > 0.001 || s.ChargesLeft == 0 {
		return false, s.CooldownLeft, s.ChargesLeft
	}
	s.Active = true
	s.ChargesLeft--
	if cfg.Duration > 0 {
		s.DurationLeft = cfg.Duration
	} else {
		if s.ID == SkillShield {
			s.ShieldCharges = cfg.ShieldCount
		}
	}
	if cfg.Cooldown > 0 {
		s.CooldownLeft = cfg.Cooldown
	}
	return true, s.CooldownLeft, s.ChargesLeft
}

func (sm *SkillManager) Tick(dt float64) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	for _, s := range sm.skills {
		if s.CooldownLeft > 0 {
			s.CooldownLeft -= dt
			if s.CooldownLeft < 0 {
				s.CooldownLeft = 0
			}
		}
		if s.DurationLeft > 0 {
			s.DurationLeft -= dt
			if s.DurationLeft <= 0 {
				s.DurationLeft = 0
				s.Active = false
			}
		}
	}
}

type Modifiers struct {
	SpeedMul   float64
	VisionAdd  float64
	HasShield  bool
	XrayActive bool
	SkillID    uint8
	Charges    uint8
	CDLeft     float64
	DurLeft    float64
}

func (sm *SkillManager) GetModifiers(playerID string) Modifiers {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	mod := Modifiers{
		SpeedMul: 1.0,
	}
	s, ok := sm.skills[playerID]
	if !ok {
		return mod
	}
	mod.SkillID = s.ID
	mod.Charges = s.ChargesLeft
	mod.CDLeft = s.CooldownLeft
	mod.DurLeft = s.DurationLeft
	cfg := sm.configs.Skills[s.ID]
	if s.Active {
		if cfg.SpeedMultiplier > 0 {
			mod.SpeedMul = cfg.SpeedMultiplier
		}
		if cfg.VisionBonus > 0 {
			mod.VisionAdd = cfg.VisionBonus
			mod.XrayActive = true
		}
	}
	if s.ID == SkillShield && s.ShieldCharges > 0 {
		mod.HasShield = true
	}
	return mod
}

func (sm *SkillManager) ConsumeShield(playerID string) (consumed, stillHas bool) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	s, ok := sm.skills[playerID]
	if !ok || s.ID != SkillShield || s.ShieldCharges == 0 {
		return false, false
	}
	s.ShieldCharges--
	if s.ShieldCharges == 0 {
		s.Active = false
	}
	return true, s.ShieldCharges > 0
}

func (sm *SkillManager) RemovePlayer(playerID string) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	delete(sm.skills, playerID)
}

func (sm *SkillManager) Snapshot(playerID string) (SkillInstance, bool) {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	s, ok := sm.skills[playerID]
	if !ok {
		return SkillInstance{}, false
	}
	return *s, true
}
