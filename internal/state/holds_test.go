package state

import (
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
)

func writeLegacyHolds(t *testing.T, dir, data string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(dir, "hold.json")
	if err := os.WriteFile(name, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return name
}

func TestHoldsMigratesFromDefaultCacheOnce(t *testing.T) {
	root := t.TempDir()
	const original = `["1.26.12"]`
	legacy := writeLegacyHolds(t, filepath.Join(root, ".cache"), original)
	s, err := Open(root, filepath.Join(root, "cache-a"), "")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s.Holds(t.Context()); err != nil || !slices.Equal(got, []string{"1.26.12"}) {
		t.Fatalf("migrated holds = %v, %v", got, err)
	}
	if got, err := os.ReadFile(legacy); err != nil || string(got) != original {
		t.Fatalf("legacy file changed: %q, %v", got, err)
	}
	if err := s.ChangeHolds(t.Context(), func([]string) ([]string, error) { return nil, nil }); err != nil {
		t.Fatal(err)
	}
	s, err = Open(root, filepath.Join(root, "cache-b"), "")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s.Holds(t.Context()); err != nil || len(got) != 0 {
		t.Fatalf("legacy holds were reimported: %v, %v", got, err)
	}
}

func TestHoldMigrationRejectsConflictingOrUnreadableState(t *testing.T) {
	for _, scenario := range []string{"conflicting", "malformed", "future schema", "missing holds"} {
		t.Run(scenario, func(t *testing.T) {
			root := t.TempDir()
			s, err := Open(root, filepath.Join(root, "override"), "")
			if err != nil {
				t.Fatal(err)
			}
			writeLegacyHolds(t, filepath.Join(root, ".cache"), `["1.26.12"]`)
			switch scenario {
			case "conflicting":
				writeLegacyHolds(t, s.CachePath, `["1.27.5"]`)
			case "malformed":
				writeLegacyHolds(t, s.CachePath, "[")
			case "future schema":
				if err := os.WriteFile(s.holdPath(), []byte(`{"schemaVersion":100,"holds":[]}`), 0o600); err != nil {
					t.Fatal(err)
				}
			case "missing holds":
				if err := os.WriteFile(s.holdPath(), []byte(`{"schemaVersion":1}`), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := s.Holds(t.Context()); err == nil {
				t.Fatal("expected a hold state error")
			}
			if err := s.WithHolds(t.Context(), func([]string) error {
				t.Error("destructive callback ran without a valid hold snapshot")
				return nil
			}); err == nil {
				t.Fatal("expected a hold state error")
			}
		})
	}
}

func TestConcurrentHoldUpdates(t *testing.T) {
	s, err := Open(t.TempDir(), "", "")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"1.25.9", "1.26.12", "1.27.5"}
	var wg sync.WaitGroup
	for _, v := range want {
		wg.Go(func() {
			if err := s.ChangeHolds(t.Context(), func(holds []string) ([]string, error) { return append(holds, v), nil }); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	got, err := s.Holds(t.Context())
	slices.Sort(got)
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("holds = %v, %v, want %v", got, err, want)
	}
}
