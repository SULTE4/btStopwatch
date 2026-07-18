package analyze

import (
	"math"
	"strings"
	"time"

	"github.com/sulte4/btStopwatch/internal/model"
)

const rapidWindow = 5 * time.Minute

func BuildResult(session model.Session, samples []model.Sample, reason string, estimated bool) model.Result {
	result := model.Result{Session: session, EndReason: reason, EstimatedEnd: estimated, Samples: samples, SampleCount: len(samples)}
	if len(samples) == 0 {
		result.EndedAt = session.StartedAt
		result.EndCapacity = session.StartCapacity
		return result
	}
	first, last := samples[0], samples[len(samples)-1]
	result.EndedAt = last.Time
	result.EndCapacity = last.Capacity
	result.Duration = last.Time.Sub(session.StartedAt)
	if hours := last.Time.Sub(first.Time).Hours(); hours > 0 {
		result.AverageRate = math.Max(0, (first.Capacity-last.Capacity)/hours)
	}
	result.Gaps = gaps(samples, session.Interval*2)
	result.RapidPeriods = rapidPeriods(samples, session.RapidThresholdPerHour)
	return result
}

func gaps(samples []model.Sample, threshold time.Duration) []model.Gap {
	var result []model.Gap
	for i := 1; i < len(samples); i++ {
		d := samples[i].Time.Sub(samples[i-1].Time)
		if d > threshold {
			result = append(result, model.Gap{Start: samples[i-1].Time, End: samples[i].Time, Duration: d})
		}
	}
	return result
}

func rapidPeriods(samples []model.Sample, threshold float64) []model.RapidPeriod {
	var points []model.RapidPeriod
	left := 0
	for right := 1; right < len(samples); right++ {
		for left < right && samples[right].Time.Sub(samples[left].Time) > rapidWindow {
			left++
		}
		d := samples[right].Time.Sub(samples[left].Time)
		if d < time.Minute {
			continue
		}
		rate := (samples[left].Capacity - samples[right].Capacity) / d.Hours()
		if rate >= threshold {
			points = append(points, model.RapidPeriod{Start: samples[left].Time, End: samples[right].Time, Rate: rate})
		}
	}
	if len(points) == 0 {
		return nil
	}
	merged := []model.RapidPeriod{points[0]}
	for _, p := range points[1:] {
		last := &merged[len(merged)-1]
		if !p.Start.After(last.End) {
			if p.End.After(last.End) {
				last.End = p.End
			}
			last.Rate = math.Max(last.Rate, p.Rate)
		} else {
			merged = append(merged, p)
		}
	}
	return merged
}

func Chart(samples []model.Sample, width, height int) string {
	if width < 10 || height < 3 || len(samples) == 0 {
		return "No battery samples"
	}
	grid := make([][]rune, height)
	for y := range grid {
		grid[y] = []rune(strings.Repeat(" ", width))
	}
	for x := 0; x < width; x++ {
		idx := 0
		if width > 1 {
			idx = int(math.Round(float64(x) * float64(len(samples)-1) / float64(width-1)))
		}
		capacity := math.Max(0, math.Min(100, samples[idx].Capacity))
		y := height - 1 - int(math.Round(capacity/100*float64(height-1)))
		grid[y][x] = '*'
	}
	lines := make([]string, height)
	for i := range grid {
		lines[i] = string(grid[i])
	}
	return strings.Join(lines, "\n")
}
