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

func TestChartDimensionsAndAxes(t *testing.T) {
	start := time.Date(2026, 7, 19, 10, 0, 0, 0, time.UTC)
	chart := Chart([]model.Sample{
		{Time: start, Capacity: 100},
		{Time: start.Add(5 * time.Minute), Capacity: 50},
		{Time: start.Add(10 * time.Minute), Capacity: 0},
	}, ChartOptions{Width: 60, Height: 10, Start: start, End: start.Add(10 * time.Minute), Interval: 5 * time.Minute})
	lines := strings.Split(chart, "\n")
	if len(lines) != 10 {
		t.Fatalf("height = %d, want 10", len(lines))
	}
	for _, line := range lines {
		if len([]rune(line)) != 60 {
			t.Fatalf("width = %d, want 60: %q", len([]rune(line)), line)
		}
	}
	for _, label := range []string{"100%", "  0%", "0m", "5m", "10m", "start 10:00:00", "end 10:10:00", "•"} {
		if !strings.Contains(chart, label) {
			t.Errorf("chart missing %q:\n%s", label, chart)
		}
	}
}

func TestChartUsesTimeSpacingAndDetectsGaps(t *testing.T) {
	start := time.Now()
	if got := timeColumn(start.Add(time.Minute), start, start.Add(10*time.Minute), 55); got >= 15 {
		t.Fatalf("one-minute sample column = %d; timestamp should place it near the start", got)
	}
	if !isChartGap(start, start.Add(3*time.Minute), time.Minute) {
		t.Fatal("expected interval gap")
	}
	if isChartGap(start, start.Add(2*time.Minute), time.Minute) {
		t.Fatal("two intervals should remain connected")
	}
}

func TestRapidDrainSupportsTenMinuteSamples(t *testing.T) {
	start := time.Now()
	session := model.Session{StartedAt: start, StartCapacity: 100, Interval: 10 * time.Minute, RapidThresholdPerHour: 20}
	result := BuildResult(session, []model.Sample{
		{Time: start, Capacity: 100},
		{Time: start.Add(10 * time.Minute), Capacity: 90},
	}, model.EndManual, false)
	if len(result.RapidPeriods) != 1 {
		t.Fatalf("rapid periods = %d, want 1", len(result.RapidPeriods))
	}
}
