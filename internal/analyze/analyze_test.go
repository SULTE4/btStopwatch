package analyze

import (
	"strings"
	"testing"
	"time"

	"github.com/sulte4/btStopwatch/internal/model"
)

func TestBuildResultFindsRapidDrainAndGap(t *testing.T) {
	start := time.Date(2026, 7, 18, 10, 0, 0, 0, time.UTC)
	session := model.Session{
		ID: "test", StartedAt: start, StartCapacity: 100,
		Interval: 5 * time.Second, RapidThresholdPerHour: 20,
	}
	samples := []model.Sample{
		{Time: start, Capacity: 100},
		{Time: start.Add(time.Minute), Capacity: 99},
		{Time: start.Add(2 * time.Minute), Capacity: 98},
		{Time: start.Add(10 * time.Minute), Capacity: 95},
	}
	result := BuildResult(session, samples, model.EndUnexpectedShutdown, true)
	if result.Duration != 10*time.Minute {
		t.Fatalf("duration = %s", result.Duration)
	}
	if result.AverageRate != 30 {
		t.Fatalf("average rate = %.1f, want 30", result.AverageRate)
	}
	if len(result.RapidPeriods) == 0 {
		t.Fatal("expected rapid drain period")
	}
	if len(result.Gaps) != 3 {
		t.Fatalf("gaps = %d, want 3", len(result.Gaps))
	}
	if !result.EstimatedEnd {
		t.Fatal("expected estimated end")
	}
}

func TestChartDimensions(t *testing.T) {
	start := time.Now()
	chart := Chart([]model.Sample{{Time: start, Capacity: 100}, {Time: start.Add(time.Minute), Capacity: 0}}, 20, 5)
	lines := strings.Split(chart, "\n")
	if len(lines) != 5 {
		t.Fatalf("height = %d, want 5", len(lines))
	}
	for _, line := range lines {
		if len([]rune(line)) != 20 {
			t.Fatalf("width = %d, want 20", len([]rune(line)))
		}
	}
}
