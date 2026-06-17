package config

import (
	"encoding/json"
	"os"
)

type ServerConfig struct {
	ListenAddr   string        `json:"listen_addr"`
	FrameRate    int           `json:"frame_rate"`
	Redis        RedisConfig   `json:"redis"`
	MongoDB      MongoConfig   `json:"mongo"`
	AntiCheat    AntiCheatCfg  `json:"anticheat"`
	Skills       []SkillCfg    `json:"skills"`
	Spectate     SpectateCfg   `json:"spectate"`
	GameDefaults GameDefaults  `json:"game_defaults"`
}

type RedisConfig struct {
	Addr     string `json:"addr"`
	Password string `json:"password"`
	DB       int    `json:"db"`
}

type MongoConfig struct {
	URI  string `json:"uri"`
	DB   string `json:"db"`
}

type AntiCheatCfg struct {
	SpeedThreshold  float64 `json:"speed_threshold"`
	TaskMinTime     float64 `json:"task_min_time"`
	KillMaxRange    float64 `json:"kill_max_range"`
	VisionMaxRange  float64 `json:"vision_max_range"`
	ReportThreshold float64 `json:"report_threshold"`
}

type SkillCfg struct {
	ID              uint8   `json:"id"`
	Name            string  `json:"name"`
	Cooldown        float64 `json:"cooldown"`
	Duration        float64 `json:"duration"`
	MaxCharges      uint8   `json:"max_charges"`
	SpeedMultiplier float64 `json:"speed_multiplier"`
	VisionBonus     float64 `json:"vision_bonus"`
	ShieldCount     uint8   `json:"shield_count"`
}

type SpectateCfg struct {
	DelayMs uint64 `json:"delay_ms"`
	FPS     int    `json:"fps"`
}

type GameDefaults struct {
	MaxPlayers      int    `json:"max_players"`
	ImpostorCount   int    `json:"impostor_count"`
	DefaultMap      string `json:"default_map"`
	SpectatorSpeed  float64 `json:"spectator_speed"`
}

func Load(path string) (*ServerConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	cfg := &ServerConfig{}
	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, err
	}
	return cfg, nil
}

func Default() *ServerConfig {
	return &ServerConfig{
		ListenAddr: ":7788",
		FrameRate:  20,
		Redis: RedisConfig{
			Addr:     "127.0.0.1:6379",
			Password: "",
			DB:       0,
		},
		MongoDB: MongoConfig{
			URI: "mongodb://127.0.0.1:27017",
			DB:  "amongus",
		},
		AntiCheat: AntiCheatCfg{
			SpeedThreshold:  8.0,
			TaskMinTime:     1.5,
			KillMaxRange:    2.0,
			VisionMaxRange:  10.0,
			ReportThreshold: 3.0,
		},
		Skills: []SkillCfg{
			{ID: 1, Name: "SpeedBoost", Cooldown: 25.0, Duration: 5.0, MaxCharges: 3, SpeedMultiplier: 2.0},
			{ID: 2, Name: "XrayVision", Cooldown: 45.0, Duration: 8.0, MaxCharges: 2, VisionBonus: 5.0},
			{ID: 3, Name: "Shield",     Cooldown: 60.0, Duration: 0,   MaxCharges: 1, ShieldCount: 1},
		},
		Spectate: SpectateCfg{
			DelayMs: 10000,
			FPS:     10,
		},
		GameDefaults: GameDefaults{
			MaxPlayers:     10,
			ImpostorCount:  2,
			DefaultMap:     "Skeld",
			SpectatorSpeed: 5.0,
		},
	}
}
