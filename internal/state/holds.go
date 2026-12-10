package state

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/gofrs/flock"
)

const holdSchemaVersion = 1

type holdState struct {
	SchemaVersion int      `json:"schemaVersion"`
	Holds         []string `json:"holds"`
}

func (s *Store) holdPath() string { return filepath.Join(s.root, "state.json") }

func (s *Store) readHoldState() (holdState, error) {
	name := s.holdPath()
	data, err := os.ReadFile(name)
	if err != nil {
		return holdState{}, err
	}
	var state holdState
	if err := json.Unmarshal(data, &state); err != nil {
		return holdState{}, fmt.Errorf("parse %s: %w", name, err)
	}
	if state.SchemaVersion != holdSchemaVersion {
		return holdState{}, fmt.Errorf("unsupported state schema %d in %s", state.SchemaVersion, name)
	}
	if state.Holds == nil {
		return holdState{}, fmt.Errorf("missing holds array in %s", name)
	}
	return state, nil
}

func (s *Store) Holds(ctx context.Context) ([]string, error) {
	state, err := s.readHoldState()
	if !errors.Is(err, os.ErrNotExist) {
		return state.Holds, err
	}
	// Avoid creating a lock file on read-only commands in a fresh installation.
	for _, dir := range s.legacyCache {
		if _, err := os.Stat(filepath.Join(dir, "hold.json")); !errors.Is(err, os.ErrNotExist) {
			var holds []string
			err = s.WithHolds(ctx, func(current []string) error {
				holds = current
				return nil
			})
			return holds, err
		}
	}
	return nil, nil
}

// PreviewHolds reads current or legacy holds without migrating storage.
func (s *Store) PreviewHolds() ([]string, error) {
	state, err := s.readHoldState()
	if errors.Is(err, os.ErrNotExist) {
		state, _, err = s.readLegacyHolds()
	}
	return state.Holds, err
}

// WithHolds keeps the hold snapshot valid until action finishes (e.g. during removal).
func (s *Store) WithHolds(ctx context.Context, action func([]string) error) error {
	return s.lockHolds(ctx, func(state holdState) error { return action(state.Holds) })
}

func (s *Store) ChangeHolds(ctx context.Context, change func([]string) ([]string, error)) error {
	return s.lockHolds(ctx, func(state holdState) error {
		holds, err := change(slices.Clone(state.Holds))
		if err != nil {
			return err
		}
		if slices.Equal(state.Holds, holds) {
			return nil
		}
		state.Holds = holds
		if state.Holds == nil {
			state.Holds = []string{}
		}
		return saveJSON(s.holdPath(), state)
	})
}

func (s *Store) lockHolds(ctx context.Context, action func(holdState) error) error {
	lock := flock.New(filepath.Join(s.root, "state.lock"))
	defer func() { _ = lock.Close() }()
	lockCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	ok, err := lock.TryLockContext(lockCtx, 20*time.Millisecond)
	if err != nil {
		return fmt.Errorf("lock govm state: %w", err)
	}
	if !ok {
		return errors.New("could not lock govm state")
	}
	state, err := s.readHoldState()
	if errors.Is(err, os.ErrNotExist) {
		state, err = s.migrateHolds()
	}
	if err != nil {
		return err
	}
	return action(state)
}

func (s *Store) migrateHolds() (holdState, error) {
	state, source, err := s.readLegacyHolds()
	if err == nil && source != "" {
		err = saveJSON(s.holdPath(), state)
	}
	return state, err
}

func (s *Store) readLegacyHolds() (holdState, string, error) {
	state := holdState{SchemaVersion: holdSchemaVersion, Holds: []string{}}
	var source string
	seen := make(map[string]bool)
	for _, dir := range s.legacyCache {
		name := filepath.Join(dir, "hold.json")
		if seen[name] {
			continue
		}
		seen[name] = true
		data, err := os.ReadFile(name)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return holdState{}, "", err
		}
		var holds []string
		if err := json.Unmarshal(data, &holds); err != nil {
			return holdState{}, "", fmt.Errorf("parse legacy holds %s: %w", name, err)
		}
		slices.Sort(holds)
		holds = slices.Compact(holds)
		if source != "" && !slices.Equal(state.Holds, holds) {
			return holdState{}, "", fmt.Errorf("conflicting hold files %s and %s; resolve them before migrating", source, name)
		}
		if len(holds) > 0 {
			state.Holds = holds
		}
		source = name
	}
	return state, source, nil
}
