package task

import "encoding/json"

func GenerateDefaultConfigs() map[string]*TaskConfig {
	configs := make(map[string]*TaskConfig)

	wiringConfigs := []struct {
		id           string
		name         string
		desc         string
		duration     float64
		posX, posY   float64
		room         string
		progress     int
		correctOrder []int
		wireCount    int
	}{
		{"wiring_1", "Fix Wiring - Electrical", "Connect the colored wires in the correct order", 10.0, 12.5, 8.3, "Electrical", 4, []int{3, 1, 4, 2}, 4},
		{"wiring_2", "Fix Wiring - Navigation", "Reconnect the navigation console wiring", 12.0, 25.0, 15.0, "Navigation", 5, []int{2, 5, 1, 4, 3}, 5},
		{"wiring_3", "Fix Wiring - Admin", "Repair the admin panel wiring system", 14.0, 37.5, 22.0, "Admin", 6, []int{4, 1, 6, 2, 5, 3}, 6},
	}

	for _, w := range wiringConfigs {
		mgCfg, _ := json.Marshal(map[string]interface{}{
			"correct_order": w.correctOrder,
			"wire_count":    w.wireCount,
		})
		configs[w.id] = &TaskConfig{
			ID:               w.id,
			Name:             w.name,
			Type:             TaskWiring,
			Description:      w.desc,
			Duration:         w.duration,
			PositionX:        w.posX,
			PositionY:        w.posY,
			RoomName:         w.room,
			RequiredProgress: w.progress,
			MinigameConfig:   mgCfg,
		}
	}

	memoryConfigs := []struct {
		id         string
		name       string
		desc       string
		duration   float64
		posX, posY float64
		room       string
		progress   int
		pairCount  int
		gridSize   int
	}{
		{"memory_1", "Accept Power Transfer - Reactor", "Match the power sequence cards", 15.0, 5.0, 30.0, "Reactor", 3, 4},
		{"memory_2", "Accept Power Transfer - Shields", "Match the shield alignment cards", 20.0, 18.0, 35.0, "Shields", 4, 4},
		{"memory_3", "Accept Power Transfer - Weapons", "Match the weapons calibration cards", 25.0, 42.0, 28.0, "Weapons", 5, 6},
	}

	for _, m := range memoryConfigs {
		mgCfg, _ := json.Marshal(map[string]interface{}{
			"pair_count": m.pairCount,
			"grid_size":  m.gridSize,
		})
		configs[m.id] = &TaskConfig{
			ID:               m.id,
			Name:             m.name,
			Type:             TaskMemory,
			Description:      m.desc,
			Duration:         m.duration,
			PositionX:        m.posX,
			PositionY:        m.posY,
			RoomName:         m.room,
			RequiredProgress: m.progress,
			MinigameConfig:   mgCfg,
		}
	}

	sliderConfigs := []struct {
		id           string
		name         string
		desc         string
		duration     float64
		posX, posY   float64
		room         string
		progress     int
		gridSize     int
		correctState []int
		maxMoves     int
	}{
		{"slider_1", "Align Engine - Lower Engine", "Slide the engine components into position", 20.0, 8.0, 45.0, "Lower Engine", 5, 3, []int{1, 2, 3, 4, 5, 6, 7, 8, 0}, 30},
		{"slider_2", "Align Engine - Upper Engine", "Calibrate the upper engine alignment", 25.0, 30.0, 50.0, "Upper Engine", 6, 3, []int{1, 2, 3, 4, 5, 6, 7, 8, 0}, 25},
		{"slider_3", "Align Engine - MedBay", "Adjust medical scanner calibration", 30.0, 50.0, 40.0, "MedBay", 7, 4, []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 0}, 50},
	}

	for _, s := range sliderConfigs {
		mgCfg, _ := json.Marshal(map[string]interface{}{
			"grid_size":     s.gridSize,
			"correct_state": s.correctState,
			"max_moves":     s.maxMoves,
		})
		configs[s.id] = &TaskConfig{
			ID:               s.id,
			Name:             s.name,
			Type:             TaskSlider,
			Description:      s.desc,
			Duration:         s.duration,
			PositionX:        s.posX,
			PositionY:        s.posY,
			RoomName:         s.room,
			RequiredProgress: s.progress,
			MinigameConfig:   mgCfg,
		}
	}

	downloadConfigs := []struct {
		id               string
		name             string
		desc             string
		duration         float64
		posX, posY       float64
		room             string
		progress         int
		requiredDuration float64
		fileSize         int
	}{
		{"download_1", "Download Data - Communications", "Download the communications log", 8.0, 15.0, 55.0, "Communications", 1, 5.0, 1024000},
		{"download_2", "Download Data - Office", "Download the office records", 10.0, 35.0, 60.0, "Office", 1, 7.0, 2048000},
		{"download_3", "Download Data - Specimen", "Download the specimen analysis data", 12.0, 55.0, 48.0, "Specimen", 1, 10.0, 4096000},
	}

	for _, d := range downloadConfigs {
		mgCfg, _ := json.Marshal(map[string]interface{}{
			"required_duration": d.requiredDuration,
			"file_size":         d.fileSize,
		})
		configs[d.id] = &TaskConfig{
			ID:               d.id,
			Name:             d.name,
			Type:             TaskDownload,
			Description:      d.desc,
			Duration:         d.duration,
			PositionX:        d.posX,
			PositionY:        d.posY,
			RoomName:         d.room,
			RequiredProgress: d.progress,
			MinigameConfig:   mgCfg,
		}
	}

	swipeConfigs := []struct {
		id             string
		name           string
		desc           string
		duration       float64
		posX, posY     float64
		room           string
		progress       int
		targetSpeed    float64
		speedTolerance float64
		direction      string
	}{
		{"swipe_1", "Swipe Card - Admin", "Swipe your access card to unlock the door", 3.0, 20.0, 65.0, "Admin", 1, 5.0, 3.0, "right"},
		{"swipe_2", "Swipe Card - Weapons", "Swipe authorization card for weapons system", 3.5, 40.0, 70.0, "Weapons", 1, 6.0, 2.5, "left"},
		{"swipe_3", "Swipe Card - Reactor", "Swipe keycard for reactor startup sequence", 4.0, 60.0, 55.0, "Reactor", 1, 4.5, 2.0, "right"},
	}

	for _, sw := range swipeConfigs {
		mgCfg, _ := json.Marshal(map[string]interface{}{
			"target_speed":    sw.targetSpeed,
			"speed_tolerance": sw.speedTolerance,
			"direction":       sw.direction,
		})
		configs[sw.id] = &TaskConfig{
			ID:               sw.id,
			Name:             sw.name,
			Type:             TaskSwipeCard,
			Description:      sw.desc,
			Duration:         sw.duration,
			PositionX:        sw.posX,
			PositionY:        sw.posY,
			RoomName:         sw.room,
			RequiredProgress: sw.progress,
			MinigameConfig:   mgCfg,
		}
	}

	return configs
}
