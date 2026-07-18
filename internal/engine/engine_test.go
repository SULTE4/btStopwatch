package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sulte4/btStopwatch/internal/model"
	"github.com/sulte4/btStopwatch/internal/store"
)

func TestRecoverFinalizesLastDurableSample(t *testing.T) {
	st := store.New(t.TempDir())
	start := time.Date(2026, 7, 18, 10, 0, 0, 0, time.UTC)
	session := model.Session{
		ID: "recover-test", StartedAt: start, StartCapacity: 100,
		Interval: 5 * time.Second, RapidThresholdPerHour: 20,
	}
	if err := st.SaveActive(session); err != nil {
		t.Fatal(err)
	}
	if err := st.AppendSample(session.ID, model.Sample{Time: start, Capacity: 100}); err != nil {
		t.Fatal(err)
	}
	last := model.Sample{Time: start.Add(2 * time.Hour), Capacity: 3}
	if err := st.AppendSample(session.ID, last); err != nil {
		t.Fatal(err)
	}

	result, recovered, err := New(st, t.TempDir()).Recover()
	if err != nil {
		t.Fatal(err)
	}
	if !recovered || !result.EstimatedEnd {
		t.Fatalf("recovered = %t, estimated = %t", recovered, result.EstimatedEnd)
	}
	if !result.EndedAt.Equal(last.Time) || result.EndCapacity != 3 {
		t.Fatalf("result did not use last sample: %+v", result)
	}
	if result.EndReason != model.EndUnexpectedShutdown {
		t.Fatalf("reason = %q", result.EndReason)
	}
}

func TestStartRejectsIntervalOutsidePresets(t *testing.T) {
	power := t.TempDir()
	for name, files := range map[string]map[string]string{
		"BAT0": {"type": "Battery\n", "capacity": "100\n", "status": "Discharging\n"},
		"AC":   {"type": "Mains\n", "online": "0\n"},
	} {
		dir := filepath.Join(power, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		for file, value := range files {
			if err := os.WriteFile(filepath.Join(dir, file), []byte(value), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}

	_, err := New(store.New(t.TempDir()), power).Start(model.Config{
		Interval: 45 * time.Second, RapidThresholdPerHour: 20,
	})
	if err == nil || !strings.Contains(err.Error(), "must be one of") {
		t.Fatalf("Start error = %v, want preset validation", err)
	}
}
