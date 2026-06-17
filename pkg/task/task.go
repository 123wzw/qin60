package task

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	TaskWiring    = 0
	TaskMemory    = 1
	TaskSlider    = 2
	TaskDownload  = 3
	TaskSwipeCard = 4
)

type TaskConfig struct {
	ID               string          `json:"id"`
	Name             string          `json:"name"`
	Type             int             `json:"type"`
	Description      string          `json:"description"`
	Duration         float64         `json:"duration"`
	PositionX        float64         `json:"position_x"`
	PositionY        float64         `json:"position_y"`
	RoomName         string          `json:"room_name"`
	RequiredProgress int             `json:"required_progress"`
	MinigameConfig   json.RawMessage `json:"minigame_config"`
}

type TaskState struct {
	ConfigID      string `json:"config_id"`
	AssignedPlayer string `json:"assigned_player"`
	Progress      int    `json:"progress"`
	StartTime     int64  `json:"start_time"`
	IsCompleted   bool   `json:"is_completed"`
	IsValidating  bool   `json:"is_validating"`
}

type TaskManager struct {
	configs      map[string]*TaskConfig
	activeTasks  map[string]*TaskState
	mu           sync.RWMutex
}

func NewTaskManager(configPath string) *TaskManager {
	tm := &TaskManager{
		configs:     make(map[string]*TaskConfig),
		activeTasks: make(map[string]*TaskState),
	}
	tm.loadConfigs(configPath)
	return tm
}

func (tm *TaskManager) loadConfigs(path string) error {
	entries, err := os.ReadDir(path)
	if err != nil {
		return fmt.Errorf("failed to read config directory: %w", err)
	}

	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}

		data, err := os.ReadFile(filepath.Join(path, entry.Name()))
		if err != nil {
			continue
		}

		var config TaskConfig
		if err := json.Unmarshal(data, &config); err != nil {
			continue
		}

		tm.configs[config.ID] = &config
	}

	if len(tm.configs) == 0 {
		defaults := GenerateDefaultConfigs()
		for id, cfg := range defaults {
			tm.configs[id] = cfg
		}
	}

	return nil
}

func (tm *TaskManager) AssignTask(taskConfigID, playerID string) *TaskState {
	tm.mu.Lock()
	defer tm.mu.Unlock()

	if _, exists := tm.configs[taskConfigID]; !exists {
		return nil
	}

	if state, exists := tm.activeTasks[taskConfigID]; exists && !state.IsCompleted {
		return nil
	}

	state := &TaskState{
		ConfigID:       taskConfigID,
		AssignedPlayer: playerID,
		Progress:       0,
		StartTime:      time.Now().Unix(),
		IsCompleted:    false,
		IsValidating:   false,
	}

	tm.activeTasks[taskConfigID] = state
	return state
}

func (tm *TaskManager) UpdateProgress(taskConfigID string, playerID string, progress int) (bool, error) {
	tm.mu.Lock()
	defer tm.mu.Unlock()

	state, exists := tm.activeTasks[taskConfigID]
	if !exists {
		return false, fmt.Errorf("task %s not found", taskConfigID)
	}

	if state.AssignedPlayer != playerID {
		return false, fmt.Errorf("player %s is not assigned to task %s", playerID, taskConfigID)
	}

	if state.IsCompleted {
		return true, nil
	}

	config, exists := tm.configs[taskConfigID]
	if !exists {
		return false, fmt.Errorf("config %s not found", taskConfigID)
	}

	state.Progress = progress

	if state.Progress >= config.RequiredProgress {
		state.IsCompleted = true
		return true, nil
	}

	return false, nil
}

func (tm *TaskManager) ValidateCompletion(taskConfigID string, playerID string, completionData []byte) (bool, string) {
	tm.mu.RLock()
	state, exists := tm.activeTasks[taskConfigID]
	if !exists {
		tm.mu.RUnlock()
		return false, "task not found"
	}

	if state.AssignedPlayer != playerID {
		tm.mu.RUnlock()
		return false, "player not assigned to this task"
	}

	if state.IsCompleted {
		tm.mu.RUnlock()
		return true, "already completed"
	}

	config, exists := tm.configs[taskConfigID]
	if !exists {
		tm.mu.RUnlock()
		return false, "config not found"
	}

	state.IsValidating = true
	tm.mu.RUnlock()

	var actions []MinigameAction
	if err := json.Unmarshal(completionData, &actions); err != nil {
		tm.mu.Lock()
		state.IsValidating = false
		tm.mu.Unlock()
		return false, "invalid completion data"
	}

	elapsed := time.Since(time.Unix(state.StartTime, 0)).Seconds()

	validator := GetValidator(config.Type)
	valid, msg := validator.Validate(config.MinigameConfig, actions, elapsed)

	tm.mu.Lock()
	state.IsValidating = false
	if valid {
		state.IsCompleted = true
		state.Progress = config.RequiredProgress
	}
	tm.mu.Unlock()

	return valid, msg
}

func (tm *TaskManager) GetActiveTasks() []*TaskState {
	tm.mu.RLock()
	defer tm.mu.RUnlock()

	tasks := make([]*TaskState, 0, len(tm.activeTasks))
	for _, state := range tm.activeTasks {
		tasks = append(tasks, state)
	}
	return tasks
}

func (tm *TaskManager) GetPlayerTasks(playerID string) []*TaskState {
	tm.mu.RLock()
	defer tm.mu.RUnlock()

	tasks := make([]*TaskState, 0)
	for _, state := range tm.activeTasks {
		if state.AssignedPlayer == playerID {
			tasks = append(tasks, state)
		}
	}
	return tasks
}

func (tm *TaskManager) ResetAll() {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	tm.activeTasks = make(map[string]*TaskState)
}

func (tm *TaskManager) GetConfig(configID string) *TaskConfig {
	tm.mu.RLock()
	defer tm.mu.RUnlock()
	return tm.configs[configID]
}

func (tm *TaskManager) GetTaskState(configID string) *TaskState {
	tm.mu.RLock()
	defer tm.mu.RUnlock()
	return tm.activeTasks[configID]
}

func (tm *TaskManager) GetAllConfigs() map[string]*TaskConfig {
	tm.mu.RLock()
	defer tm.mu.RUnlock()
	result := make(map[string]*TaskConfig)
	for k, v := range tm.configs {
		result[k] = v
	}
	return result
}
