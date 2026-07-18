package analyze

import (
	"fmt"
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
	result.RapidPeriods = rapidPeriods(samples, session.RapidThresholdPerHour, session.Interval)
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

func rapidPeriods(samples []model.Sample, threshold float64, interval time.Duration) []model.RapidPeriod {
	var points []model.RapidPeriod
	window := max(rapidWindow, interval)
	for right := 1; right < len(samples); right++ {
		left := right - 1
		for left > 0 && samples[right].Time.Sub(samples[left-1].Time) <= window {
			left--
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

type ChartOptions struct {
	Width    int
	Height   int
	Start    time.Time
	End      time.Time
	Interval time.Duration
}

func Chart(samples []model.Sample, options ChartOptions) string {
	if options.Width < 24 || options.Height < 7 || len(samples) == 0 {
		return "No battery samples"
	}

	const labelWidth = 5
	plotWidth := options.Width - labelWidth
	plotHeight := options.Height - 3
	start, end := chartRange(samples, options.Start, options.End)
	grid := make([][]rune, plotHeight)
	for y := range grid {
		grid[y] = []rune(strings.Repeat(" ", plotWidth))
		grid[y][0] = '│'
	}

	for _, tick := range []int{100, 75, 50, 25, 0} {
		y := capacityRow(float64(tick), plotHeight)
		grid[y][0] = '┤'
	}

	previousX, previousY := -1, -1
	var previousTime time.Time
	for _, sample := range samples {
		if sample.Time.Before(start) || sample.Time.After(end) {
			continue
		}
		x := timeColumn(sample.Time, start, end, plotWidth)
		y := capacityRow(sample.Capacity, plotHeight)
		if previousX >= 0 && !isChartGap(previousTime, sample.Time, options.Interval) {
			drawLine(grid, previousX, previousY, x, y)
		}
		grid[y][x] = '●'
		previousX, previousY, previousTime = x, y, sample.Time
	}

	lines := make([]string, 0, options.Height)
	for y, row := range grid {
		label := ""
		for _, tick := range []int{100, 75, 50, 25, 0} {
			if y == capacityRow(float64(tick), plotHeight) {
				label = fmt.Sprintf("%3d%%", tick)
				break
			}
		}
		lines = append(lines, fmt.Sprintf("%4s %s", label, string(row)))
	}
	lines = append(lines, strings.Repeat(" ", labelWidth)+"└"+strings.Repeat("─", plotWidth-1))
	lines = append(lines, strings.Repeat(" ", labelWidth)+elapsedLabels(end.Sub(start), plotWidth))
	lines = append(lines, clockLabels(start, end, options.Width))
	return strings.Join(lines, "\n")
}

func chartRange(samples []model.Sample, start, end time.Time) (time.Time, time.Time) {
	if start.IsZero() {
		start = samples[0].Time
	}
	if end.IsZero() {
		end = samples[len(samples)-1].Time
	}
	if !end.After(start) {
		end = start.Add(time.Second)
	}
	return start, end
}

func capacityRow(capacity float64, height int) int {
	capacity = math.Max(0, math.Min(100, capacity))
	return int(math.Round((100 - capacity) / 100 * float64(height-1)))
}

func timeColumn(value, start, end time.Time, width int) int {
	fraction := float64(value.Sub(start)) / float64(end.Sub(start))
	fraction = math.Max(0, math.Min(1, fraction))
	return 1 + int(math.Round(fraction*float64(width-2)))
}

func isChartGap(previous, current time.Time, interval time.Duration) bool {
	return interval > 0 && current.Sub(previous) > 2*interval
}

func drawLine(grid [][]rune, x0, y0, x1, y1 int) {
	dx, dy := absInt(x1-x0), -absInt(y1-y0)
	sx, sy := -1, -1
	if x0 < x1 {
		sx = 1
	}
	if y0 < y1 {
		sy = 1
	}
	err := dx + dy
	for {
		if grid[y0][x0] == ' ' {
			grid[y0][x0] = '•'
		}
		if x0 == x1 && y0 == y1 {
			return
		}
		e2 := 2 * err
		if e2 >= dy {
			err += dy
			x0 += sx
		}
		if e2 <= dx {
			err += dx
			y0 += sy
		}
	}
}

func absInt(value int) int {
	if value < 0 {
		return -value
	}
	return value
}

func elapsedLabels(duration time.Duration, width int) string {
	line := []rune(strings.Repeat(" ", width))
	startLabel := "0m"
	middleLabel := formatAxisDuration(duration / 2)
	endLabel := formatAxisDuration(duration)
	placeLabel(line, startLabel, 1)
	endStart := max(1, width-len([]rune(endLabel)))
	placeLabel(line, endLabel, endStart)
	middleStart := width/2 - len([]rune(middleLabel))/2
	if middleStart > 1+len(startLabel) && middleStart+len([]rune(middleLabel))+1 < endStart {
		placeLabel(line, middleLabel, middleStart)
	}
	return string(line)
}

func placeLabel(line []rune, label string, start int) {
	for i, character := range []rune(label) {
		if start+i >= 0 && start+i < len(line) {
			line[start+i] = character
		}
	}
}

func formatAxisDuration(duration time.Duration) string {
	if duration < time.Minute {
		return fmt.Sprintf("%ds", max(0, int(duration.Round(time.Second)/time.Second)))
	}
	if duration < time.Hour {
		return fmt.Sprintf("%dm", int(duration.Round(time.Minute)/time.Minute))
	}
	hours := int(duration / time.Hour)
	minutes := int(duration % time.Hour / time.Minute)
	if minutes == 0 {
		return fmt.Sprintf("%dh", hours)
	}
	return fmt.Sprintf("%dh%02dm", hours, minutes)
}

func clockLabels(start, end time.Time, width int) string {
	left := "start " + start.Format("15:04:05")
	right := "end " + end.Format("15:04:05")
	gap := width - len(left) - len(right)
	if gap < 1 {
		left = start.Format("15:04")
		right = end.Format("15:04")
		gap = max(1, width-len(left)-len(right))
	}
	return left + strings.Repeat(" ", gap) + right
}
