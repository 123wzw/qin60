package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"amongus-server/internal/config"
	"amongus-server/pkg/game"
	"amongus-server/pkg/network"
	"amongus-server/pkg/room"
	"amongus-server/pkg/skill"
)

func main() {
	configPath := flag.String("config", "configs/config.json", "path to config file")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Printf("Warning: failed to load config from %s, using defaults: %v", *configPath, err)
		cfg = config.Default()
	}

	skillTable := skill.DefaultConfigTable()
	if len(cfg.Skills) > 0 {
		for _, sc := range cfg.Skills {
			if sc.ID > 0 && sc.ID < skill.SkillMax && sc.Name != "" {
				skillTable.Skills[sc.ID] = skill.SkillConfig{
					ID:              sc.ID,
					Name:            sc.Name,
					Cooldown:        sc.Cooldown,
					Duration:        sc.Duration,
					MaxCharges:      sc.MaxCharges,
					SpeedMultiplier: sc.SpeedMultiplier,
					VisionBonus:     sc.VisionBonus,
					ShieldCount:     sc.ShieldCount,
				}
			}
		}
	}

	log.Printf("Server config loaded: addr=%s, fps=%d", cfg.ListenAddr, cfg.FrameRate)
	log.Printf("Redis: %s, MongoDB: %s/%s", cfg.Redis.Addr, cfg.MongoDB.URI, cfg.MongoDB.DB)
	log.Printf("AntiCheat: speed=%.1f, task_min=%.1f, kill_range=%.1f, vision=%.1f, report_threshold=%.1f",
		cfg.AntiCheat.SpeedThreshold, cfg.AntiCheat.TaskMinTime,
		cfg.AntiCheat.KillMaxRange, cfg.AntiCheat.VisionMaxRange, cfg.AntiCheat.ReportThreshold)
	log.Printf("Skills: %d configured (SpeedBoost CD=%.0fs, Xray CD=%.0fs, Shield CD=%.0fs)",
		len(cfg.Skills),
		skillTable.Skills[skill.SkillSpeedBoost].Cooldown,
		skillTable.Skills[skill.SkillXrayVision].Cooldown,
		skillTable.Skills[skill.SkillShield].Cooldown)
	log.Printf("Spectate: delay=%dms, fps=%d", cfg.Spectate.DelayMs, cfg.Spectate.FPS)
	log.Printf("Defaults: max_players=%d, impostors=%d, map=%s, spec_speed=%.1f",
		cfg.GameDefaults.MaxPlayers, cfg.GameDefaults.ImpostorCount,
		cfg.GameDefaults.DefaultMap, cfg.GameDefaults.SpectatorSpeed)

	server := network.NewServer(cfg.ListenAddr)
	if err := server.Start(); err != nil {
		log.Fatalf("Failed to start network server: %v", err)
	}
	log.Printf("Network server listening on %s", cfg.ListenAddr)

	roomMgr := room.NewRoomManager()
	roomMgr.DefaultSkillTable = skillTable
	roomMgr.DefaultSpecSpeed = cfg.GameDefaults.SpectatorSpeed
	loop := game.NewGameLoop(roomMgr, server, cfg.FrameRate, cfg.AntiCheat, skillTable, cfg.Spectate.DelayMs)
	loop.Start()
	log.Println("Game loop started")

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	sig := <-sigCh
	log.Printf("Received signal %v, shutting down...", sig)

	loop.Stop()
	server.Close()
	fmt.Println("Server stopped gracefully")
}
