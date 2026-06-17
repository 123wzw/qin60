package task

import (
	"encoding/json"
	"fmt"
)

type MinigameValidator interface {
	Validate(config json.RawMessage, actions []MinigameAction, duration float64) (bool, string)
}

type MinigameAction struct {
	Timestamp  float64         `json:"timestamp"`
	ActionType string          `json:"action_type"`
	Data       json.RawMessage `json:"data"`
}

type WiringValidator struct{}

type wiringConfig struct {
	CorrectOrder []int `json:"correct_order"`
	WireCount    int   `json:"wire_count"`
}

type wiringActionData struct {
	From int `json:"from"`
	To   int `json:"to"`
}

func (w *WiringValidator) Validate(config json.RawMessage, actions []MinigameAction, duration float64) (bool, string) {
	if duration < 2.0 {
		return false, "completed too fast"
	}

	var cfg wiringConfig
	if err := json.Unmarshal(config, &cfg); err != nil {
		return false, "invalid wiring config"
	}

	if len(actions) < cfg.WireCount {
		return false, fmt.Sprintf("expected %d connections, got %d", cfg.WireCount, len(actions))
	}

	for i, action := range actions {
		if action.ActionType != "connect" {
			return false, fmt.Sprintf("invalid action type at step %d", i)
		}

		var data wiringActionData
		if err := json.Unmarshal(action.Data, &data); err != nil {
			return false, fmt.Sprintf("invalid action data at step %d", i)
		}

		if i < len(cfg.CorrectOrder) {
			if data.To != cfg.CorrectOrder[i] {
				return false, fmt.Sprintf("wrong connection at step %d", i)
			}
		}
	}

	return true, "wiring completed successfully"
}

type MemoryValidator struct{}

type memoryConfig struct {
	PairCount int `json:"pair_count"`
	GridSize  int `json:"grid_size"`
}

type memoryActionData struct {
	CardIndex int `json:"card_index"`
	CardID    int `json:"card_id"`
}

func (m *MemoryValidator) Validate(config json.RawMessage, actions []MinigameAction, duration float64) (bool, string) {
	var cfg memoryConfig
	if err := json.Unmarshal(config, &cfg); err != nil {
		return false, "invalid memory config"
	}

	flips := make(map[int][]int)
	for _, action := range actions {
		if action.ActionType != "flip" {
			continue
		}

		var data memoryActionData
		if err := json.Unmarshal(action.Data, &data); err != nil {
			return false, "invalid flip data"
		}

		flips[data.CardID] = append(flips[data.CardID], data.CardIndex)
	}

	for id, indices := range flips {
		if len(indices) != 2 {
			return false, fmt.Sprintf("card %d has %d flips instead of 2", id, len(indices))
		}
	}

	if len(flips) != cfg.PairCount {
		return false, fmt.Sprintf("expected %d pairs, matched %d", cfg.PairCount, len(flips))
	}

	minDuration := float64(cfg.PairCount) * 0.5
	if duration < minDuration {
		return false, "completed too fast"
	}

	return true, "memory task completed successfully"
}

type SliderValidator struct{}

type sliderConfig struct {
	GridSize     int   `json:"grid_size"`
	CorrectState []int `json:"correct_state"`
	MaxMoves     int   `json:"max_moves"`
}

type sliderActionData struct {
	From int `json:"from"`
	To   int `json:"to"`
}

func (s *SliderValidator) Validate(config json.RawMessage, actions []MinigameAction, duration float64) (bool, string) {
	var cfg sliderConfig
	if err := json.Unmarshal(config, &cfg); err != nil {
		return false, "invalid slider config"
	}

	moveCount := 0
	for _, action := range actions {
		if action.ActionType == "move" {
			moveCount++
		}
	}

	if moveCount > cfg.MaxMoves {
		return false, fmt.Sprintf("too many moves: %d (max %d)", moveCount, cfg.MaxMoves)
	}

	if moveCount < cfg.GridSize-1 {
		return false, "too few moves to solve puzzle"
	}

	if len(cfg.CorrectState) > 0 {
		state := make([]int, cfg.GridSize*cfg.GridSize)
		for i := range state {
			state[i] = i
		}

		for _, action := range actions {
			if action.ActionType != "move" {
				continue
			}

			var data sliderActionData
			if err := json.Unmarshal(action.Data, &data); err != nil {
				return false, "invalid move data"
			}

			if data.From >= 0 && data.From < len(state) && data.To >= 0 && data.To < len(state) {
				state[data.From], state[data.To] = state[data.To], state[data.From]
			}
		}

		for i, v := range state {
			if i < len(cfg.CorrectState) && v != cfg.CorrectState[i] {
				return false, "puzzle not in correct final state"
			}
		}
	}

	return true, "slider puzzle completed successfully"
}

type DownloadValidator struct{}

type downloadConfig struct {
	RequiredDuration float64 `json:"required_duration"`
	FileSize         int     `json:"file_size"`
}

type downloadActionData struct {
	BytesDownloaded int `json:"bytes_downloaded"`
	TotalBytes      int `json:"total_bytes"`
}

func (d *DownloadValidator) Validate(config json.RawMessage, actions []MinigameAction, duration float64) (bool, string) {
	var cfg downloadConfig
	if err := json.Unmarshal(config, &cfg); err != nil {
		return false, "invalid download config"
	}

	if duration < cfg.RequiredDuration {
		return false, fmt.Sprintf("download time %.1fs less than required %.1fs", duration, cfg.RequiredDuration)
	}

	if len(actions) == 0 {
		return false, "no download actions recorded"
	}

	lastAction := actions[len(actions)-1]
	var data downloadActionData
	if err := json.Unmarshal(lastAction.Data, &data); err != nil {
		return false, "invalid download data"
	}

	if data.TotalBytes > 0 && data.BytesDownloaded < data.TotalBytes {
		return false, fmt.Sprintf("download incomplete: %d/%d bytes", data.BytesDownloaded, data.TotalBytes)
	}

	return true, "download completed successfully"
}

type SwipeCardValidator struct{}

type swipeCardConfig struct {
	TargetSpeed   float64 `json:"target_speed"`
	SpeedTolerance float64 `json:"speed_tolerance"`
	Direction     string  `json:"direction"`
}

type swipeActionData struct {
	Speed     float64 `json:"speed"`
	Direction string  `json:"direction"`
}

func (s *SwipeCardValidator) Validate(config json.RawMessage, actions []MinigameAction, duration float64) (bool, string) {
	var cfg swipeCardConfig
	if err := json.Unmarshal(config, &cfg); err != nil {
		return false, "invalid swipe card config"
	}

	var swipeAction *MinigameAction
	for _, action := range actions {
		if action.ActionType == "swipe" {
			swipeAction = &action
			break
		}
	}

	if swipeAction == nil {
		return false, "no swipe action found"
	}

	var data swipeActionData
	if err := json.Unmarshal(swipeAction.Data, &data); err != nil {
		return false, "invalid swipe data"
	}

	if cfg.Direction != "" && data.Direction != cfg.Direction {
		return false, fmt.Sprintf("wrong direction: expected %s, got %s", cfg.Direction, data.Direction)
	}

	if cfg.SpeedTolerance > 0 {
		diff := data.Speed - cfg.TargetSpeed
		if diff < 0 {
			diff = -diff
		}
		if diff > cfg.SpeedTolerance {
			return false, fmt.Sprintf("speed %.1f outside tolerance of %.1f±%.1f", data.Speed, cfg.TargetSpeed, cfg.SpeedTolerance)
		}
	}

	return true, "swipe card completed successfully"
}

func GetValidator(taskType int) MinigameValidator {
	switch taskType {
	case TaskWiring:
		return &WiringValidator{}
	case TaskMemory:
		return &MemoryValidator{}
	case TaskSlider:
		return &SliderValidator{}
	case TaskDownload:
		return &DownloadValidator{}
	case TaskSwipeCard:
		return &SwipeCardValidator{}
	default:
		return &WiringValidator{}
	}
}
