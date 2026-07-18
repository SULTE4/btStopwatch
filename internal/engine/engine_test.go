package engine

import (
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
