package model

import (
	"testing"
	"time"
)

func TestSampleIntervalPresets(t *testing.T) {
	if DefaultConfig().Interval != time.Minute {
		t.Fatalf("default interval = %s, want 1m", DefaultConfig().Interval)
	}
	for _, interval := range SampleIntervals {
		if !IsSampleInterval(interval) {
			t.Errorf("preset %s was rejected", interval)
		}
	}
	if IsSampleInterval(45 * time.Second) {
		t.Fatal("45s should not be an accepted preset")
	}
}

func TestNearestSampleIntervalPrefersLongerOnTie(t *testing.T) {
	for input, want := range map[time.Duration]time.Duration{
		0:                                     time.Minute,
		22*time.Second + 500*time.Millisecond: 30 * time.Second,
		45 * time.Second:                      time.Minute,
		8 * time.Minute:                       10 * time.Minute,
	} {
		if got := NearestSampleInterval(input); got != want {
			t.Errorf("nearest interval to %s = %s, want %s", input, got, want)
		}
	}
}
