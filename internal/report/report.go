package report

import (
	"fmt"
	"strings"
	"time"

	"github.com/sulte4/btStopwatch/internal/analyze"
	"github.com/sulte4/btStopwatch/internal/model"
)

func Text(result model.Result) string {
	var b strings.Builder
	estimated := ""
	if result.EstimatedEnd {
		estimated = " (estimated from last durable sample)"
	}
	fmt.Fprintf(&b, "BATTERY STOPWATCH RESULT\n")
	fmt.Fprintf(&b, "Session:       %s\n", result.Session.ID)
	fmt.Fprintf(&b, "Started:       %s\n", result.Session.StartedAt.Format(time.RFC3339))
	fmt.Fprintf(&b, "Ended:         %s%s\n", result.EndedAt.Format(time.RFC3339), estimated)
	fmt.Fprintf(&b, "Duration:      %s\n", FormatDuration(result.Duration))
	fmt.Fprintf(&b, "Charge:        %.1f%% -> %.1f%%\n", result.Session.StartCapacity, result.EndCapacity)
	fmt.Fprintf(&b, "End reason:    %s\n", Reason(result.EndReason))
	fmt.Fprintf(&b, "Average drain: %.1f%%/hour\n", result.AverageRate)
	fmt.Fprintf(&b, "Samples:       %d (every %s)\n", result.SampleCount, result.Session.Interval)
	fmt.Fprintf(&b, "Rapid periods: %d\n", len(result.RapidPeriods))
	fmt.Fprintf(&b, "Sampling gaps: %d\n", len(result.Gaps))

	if len(result.RapidPeriods) > 0 {
		b.WriteString("\nRAPID DRAIN\n")
		for _, period := range result.RapidPeriods {
			fmt.Fprintf(&b, "%s - %s  %.1f%%/hour\n",
				period.Start.Format("15:04:05"), period.End.Format("15:04:05"), period.Rate)
		}
	}
	if len(result.Gaps) > 0 {
		b.WriteString("\nSUSPEND / SAMPLE GAPS\n")
		for _, gap := range result.Gaps {
			fmt.Fprintf(&b, "%s - %s  %s\n",
				gap.Start.Format("15:04:05"), gap.End.Format("15:04:05"), FormatDuration(gap.Duration))
		}
	}
	b.WriteString("\nBATTERY CHART (100% top, 0% bottom)\n")
	b.WriteString(analyze.Chart(result.Samples, analyze.ChartOptions{Width: 72, Height: 14, Start: result.Session.StartedAt, End: result.EndedAt, Interval: result.Session.Interval}))
	b.WriteByte('\n')
	return b.String()
}

func Reason(reason string) string {
	switch reason {
	case model.EndManual:
		return "stopped manually"
	case model.EndACConnected:
		return "interrupted by AC connection"
	case model.EndUnexpectedShutdown:
		return "battery shutdown / unexpected stop"
	default:
		return reason
	}
}

func FormatDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	d = d.Round(time.Second)
	h := int(d / time.Hour)
	m := int(d % time.Hour / time.Minute)
	s := int(d % time.Minute / time.Second)
	return fmt.Sprintf("%02d:%02d:%02d", h, m, s)
}
