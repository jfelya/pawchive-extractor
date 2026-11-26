package bot

import (
	"encoding/json"
	"os"
	"time"
)

// State is the polling bookkeeping that must survive a restart.
type State struct {
	Offset     int64     `json:"offset"`
	LastPollAt time.Time `json:"lastPollAt"`
	LastError  string    `json:"lastError,omitempty"`
}

// LoadState reads bot-state.json.
func LoadState(path string) (State, error) {
	var s State
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return s, err
	}
	if len(b) > 0 {
		err = json.Unmarshal(b, &s)
	}
	return s, err
}

// Save writes bot-state.json atomically.
func (s State) Save(path string) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
