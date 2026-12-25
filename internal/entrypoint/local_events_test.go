//go:build !core

package entrypoint

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// rotationFile puts an event_rotation.json in a data folder of its own.
func rotationFile(t *testing.T, contents string) {
	t.Helper()
	t.Setenv("BELFAST_DATA", t.TempDir())
	path := gamedata.RotationPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
}

func rotationNow(t *testing.T) gamedata.RotationConfig {
	t.Helper()
	config, _, ok, err := gamedata.ReadRotation()
	if err != nil || !ok {
		t.Fatalf("the rotation file: %v %v", ok, err)
	}
	return config
}

const twoRotations = `"rotations": [{"id": "rA", "name": "A", "events": []}, {"id": "rB", "name": "B", "events": []}]`

// TestLocal_Rotation_FirstDay: the rotation an installation comes with has no
// day, and gets the one of the first start; the next ones leave it.
func TestLocal_Rotation_FirstDay(t *testing.T) {
	rotationFile(t, `{"active": "rA", "activated_at": "", `+twoRotations+`}`)
	today := time.Now().In(gamedata.Zone()).Format(time.DateOnly)
	startRotation()
	if config := rotationNow(t); config.ActivatedAt != today || config.Started["rA"] != today || config.Active != "rA" || len(config.Rotations) != 2 {
		t.Errorf("after the first start: %+v", config)
	}
	rotationFile(t, `{"active": "rA", "activated_at": "2026-12-01", `+twoRotations+`}`)
	startRotation()
	if config := rotationNow(t); config.ActivatedAt != "2026-12-01" {
		t.Errorf("a rotation with its day starts on %s", config.ActivatedAt)
	}
	rotationFile(t, `{"active": "", "activated_at": "", `+twoRotations+`}`)
	startRotation()
	if config := rotationNow(t); config.ActivatedAt != "" || config.Active != "" {
		t.Errorf("the official calendar got a rotation: %+v", config)
	}
}

// TestLocal_Rotation_StartedByAClockAhead: a rotation keeps the day it was
// first chosen, unless a clock that was ahead wrote one that hasn't come.
func TestLocal_Rotation_StartedByAClockAhead(t *testing.T) {
	now := time.Now().In(gamedata.Zone())
	today, later := now.Format(time.DateOnly), now.AddDate(0, 0, 5).Format(time.DateOnly)
	rotationFile(t, `{"active": "rA", "activated_at": "", "started": {"rA": "2026-12-01", "rB": "`+later+`"}, `+twoRotations+`}`)
	for id, want := range map[string]string{"rA": "2026-12-01", "rB": today} {
		since, _, err := saveRotation(id, false)
		if err != nil || since != want {
			t.Errorf("%s starts on %s (%v), expected %s", id, since, err, want)
		}
	}
}
