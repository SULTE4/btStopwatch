package model

import "time"

var SampleIntervals = []time.Duration{
	5 * time.Second,
	15 * time.Second,
	30 * time.Second,
	time.Minute,
	2 * time.Minute,
	3 * time.Minute,
	5 * time.Minute,
	10 * time.Minute,
}

const (
	EndManual             = "manual"
	EndACConnected        = "ac_connected"
	EndUnexpectedShutdown = "unexpected_shutdown"
)

type Sample struct {
	Time       time.Time `json:"time"`
	Capacity   float64   `json:"capacity"`
	Status     string    `json:"status"`
	OnAC       bool      `json:"on_ac"`
	EnergyNow  float64   `json:"energy_now_wh,omitempty"`
	EnergyFull float64   `json:"energy_full_wh,omitempty"`
	PowerNow   float64   `json:"power_now_w,omitempty"`
	VoltageNow float64   `json:"voltage_now_v,omitempty"`
}

type Session struct {
	ID                    string        `json:"id"`
	StartedAt             time.Time     `json:"started_at"`
	StartCapacity         float64       `json:"start_capacity"`
	Interval              time.Duration `json:"interval"`
	RapidThresholdPerHour float64       `json:"rapid_threshold_per_hour"`
	PID                   int           `json:"pid,omitempty"`
}

type RapidPeriod struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
	Rate  float64   `json:"rate_percent_per_hour"`
}

type Gap struct {
	Start    time.Time     `json:"start"`
	End      time.Time     `json:"end"`
	Duration time.Duration `json:"duration"`
}

type Result struct {
	Session      Session       `json:"session"`
	EndedAt      time.Time     `json:"ended_at"`
	EndCapacity  float64       `json:"end_capacity"`
	Duration     time.Duration `json:"duration"`
	EndReason    string        `json:"end_reason"`
	EstimatedEnd bool          `json:"estimated_end"`
	SampleCount  int           `json:"sample_count"`
	AverageRate  float64       `json:"average_rate_percent_per_hour"`
	RapidPeriods []RapidPeriod `json:"rapid_periods,omitempty"`
	Gaps         []Gap         `json:"gaps,omitempty"`
	Samples      []Sample      `json:"samples"`
}

type Config struct {
	Interval              time.Duration `json:"interval"`
	RapidThresholdPerHour float64       `json:"rapid_threshold_per_hour"`
}

func DefaultConfig() Config {
	return Config{Interval: time.Minute, RapidThresholdPerHour: 20}
}

func IsSampleInterval(interval time.Duration) bool {
	for _, candidate := range SampleIntervals {
		if interval == candidate {
			return true
		}
	}
	return false
}

func NearestSampleInterval(interval time.Duration) time.Duration {
	if interval <= 0 {
		return DefaultConfig().Interval
	}
	best := SampleIntervals[0]
	bestDistance := absDuration(interval - best)
	for _, candidate := range SampleIntervals[1:] {
		distance := absDuration(interval - candidate)
		if distance < bestDistance || distance == bestDistance && candidate > best {
			best, bestDistance = candidate, distance
		}
	}
	return best
}

func absDuration(value time.Duration) time.Duration {
	if value < 0 {
		return -value
	}
	return value
}
