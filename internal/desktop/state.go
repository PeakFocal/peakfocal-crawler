// SPDX-License-Identifier: Apache-2.0

package desktop

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

// MaxRecent caps the recent-crawls list.
const MaxRecent = 20

// Recent is one recently used crawl file.
type Recent struct {
	Path     string    `json:"path"`
	Name     string    `json:"name"`
	StartURL string    `json:"start_url,omitempty"`
	URLs     int64     `json:"urls"`
	OpenedAt time.Time `json:"opened_at"`
	// Missing is set when the file no longer exists; it is computed on
	// reading, never stored.
	Missing bool `json:"missing,omitempty"`
}

// appState is the desktop app's own state file: nothing in it leaves the
// machine, and it holds no crawl data or secrets.
type appState struct {
	ActiveProfile string   `json:"active_profile,omitempty"`
	Recent        []Recent `json:"recent,omitempty"`
	// UpdateCheck is the update-check setting; absent means on (the
	// default of PRD question 9).
	UpdateCheck *bool `json:"update_check,omitempty"`
}

func (s appState) updateCheck() bool { return s.UpdateCheck == nil || *s.UpdateCheck }

type stateStore struct {
	path string
	mu   sync.Mutex
}

func (s *stateStore) load() (appState, error) {
	var st appState
	b, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return st, fmt.Errorf("read state: %w", err)
	}
	if err := json.Unmarshal(b, &st); err != nil {
		// A damaged state file is not worth refusing to start over:
		// start empty, and the next save replaces it.
		return appState{}, nil //nolint:nilerr // a corrupt state file is replaced, not fatal
	}
	return st, nil
}

func (s *stateStore) save(st appState) error {
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return fmt.Errorf("encode state: %w", err)
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("save state: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".state-*")
	if err != nil {
		return fmt.Errorf("save state: %w", err)
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(b); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("save state: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("save state: %w", err)
	}
	if err := os.Rename(tmp.Name(), s.path); err != nil {
		return fmt.Errorf("save state: %w", err)
	}
	return nil
}

// update loads, changes and saves the state under the lock.
func (s *stateStore) update(f func(*appState)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.load()
	if err != nil {
		return err
	}
	f(&st)
	return s.save(st)
}

func (s *stateStore) read() (appState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.load()
}

// touch puts r first in the recent list, replacing an entry for the same
// path, and keeps at most MaxRecent.
func touch(list []Recent, r Recent) []Recent {
	r.Missing = false
	out := []Recent{r}
	for _, e := range list {
		if e.Path != r.Path {
			out = append(out, e)
		}
	}
	if len(out) > MaxRecent {
		out = out[:MaxRecent]
	}
	return out
}

func forget(list []Recent, path string) []Recent {
	return slices.DeleteFunc(slices.Clone(list), func(e Recent) bool { return e.Path == path })
}
