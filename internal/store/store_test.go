package store

import (
	"os"
	"testing"
	"time"

	"github.com/sulte4/btStopwatch/internal/model"
)

func TestSessionPersistenceAndResultHistory(t *testing.T) {
	st := New(t.TempDir())
	session := model.Session{
		ID: "20260718-120000-test", StartedAt: time.Now(), StartCapacity: 80,
		Interval: 5 * time.Second, RapidThresholdPerHour: 20,
	}
	if err := st.SaveActive(session); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := st.AppendSample(session.ID, model.Sample{Time: session.StartedAt.Add(time.Duration(i) * time.Second), Capacity: 80 - float64(i)}); err != nil {
			t.Fatal(err)
		}
	}
	f, err := os.OpenFile(st.samplePath(session.ID), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString("{partial")
	_ = f.Close()

	samples, err := st.LoadSamples(session.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(samples) != 2 {
		t.Fatalf("samples = %d, want 2", len(samples))
	}
	result := model.Result{Session: session, EndedAt: samples[1].Time, EndCapacity: 79, Duration: time.Second, Samples: samples}
	if err := st.SaveResult(result, "report\n"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.LoadActive(); err != ErrNoActiveSession {
		t.Fatalf("active error = %v", err)
	}
	results, err := st.ListResults()
	if err != nil || len(results) != 1 {
		t.Fatalf("results = %d, err = %v", len(results), err)
	}
	reportBytes, err := os.ReadFile(st.ReportPath(session.ID))
	if err != nil || string(reportBytes) != "report\n" {
		t.Fatalf("report = %q, err = %v", reportBytes, err)
	}
}

func TestLoadConfigNormalizesLegacyInterval(t *testing.T) {
	st := New(t.TempDir())
	if err := st.SaveConfig(model.Config{Interval: 45 * time.Second, RapidThresholdPerHour: 20}); err != nil {
		t.Fatal(err)
	}
	if got := st.LoadConfig().Interval; got != time.Minute {
		t.Fatalf("normalized interval = %s, want 1m", got)
	}
}

func TestWorkerLockReportsRunning(t *testing.T) {
	st := New(t.TempDir())
	lock, err := st.AcquireWorkerLock()
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	running, err := st.WorkerRunning()
	if err != nil {
		t.Fatal(err)
	}
	if !running {
		t.Fatal("expected held worker lock to report running")
	}
}
