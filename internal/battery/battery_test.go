package battery

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestReadAggregatesBatteriesAndAC(t *testing.T) {
	root := t.TempDir()
	writeSupply(t, root, "BAT0", map[string]string{
		"type": "Battery", "capacity": "50", "energy_now": "30000000",
		"energy_full": "60000000", "power_now": "8000000", "voltage_now": "12000000", "status": "Discharging",
	})
	writeSupply(t, root, "BAT1", map[string]string{
		"type": "Battery", "capacity": "100", "energy_now": "40000000",
		"energy_full": "40000000", "power_now": "4000000", "voltage_now": "12000000", "status": "Full",
	})
	writeSupply(t, root, "AC", map[string]string{"type": "Mains", "online": "0"})
	now := time.Date(2026, 7, 18, 12, 0, 0, 0, time.UTC)
	reader := NewReader(root)
	reader.Now = func() time.Time { return now }

	sample, err := reader.Read()
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(sample.Capacity-70) > 0.01 {
		t.Fatalf("capacity = %.2f, want 70", sample.Capacity)
	}
	if sample.EnergyNow != 70 || sample.EnergyFull != 100 || sample.PowerNow != 12 {
		t.Fatalf("unexpected energy values: %+v", sample)
	}
	if sample.OnAC {
		t.Fatal("expected AC to be disconnected")
	}
	if !sample.Time.Equal(now) {
		t.Fatalf("time = %s, want %s", sample.Time, now)
	}
}

func TestReadDetectsConnectedAC(t *testing.T) {
	root := t.TempDir()
	writeSupply(t, root, "BAT0", map[string]string{"type": "Battery", "capacity": "80", "status": "Charging"})
	writeSupply(t, root, "ACAD", map[string]string{"type": "Mains", "online": "1"})
	sample, err := NewReader(root).Read()
	if err != nil {
		t.Fatal(err)
	}
	if !sample.OnAC || sample.Status != "Charging" {
		t.Fatalf("unexpected sample: %+v", sample)
	}
}

func TestReadWithoutBattery(t *testing.T) {
	root := t.TempDir()
	writeSupply(t, root, "AC", map[string]string{"type": "Mains", "online": "1"})
	if _, err := NewReader(root).Read(); err != ErrNoBattery {
		t.Fatalf("error = %v, want ErrNoBattery", err)
	}
}

func writeSupply(t *testing.T, root, name string, files map[string]string) {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for file, value := range files {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(value+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestReadConvertsChargeAndCurrentUsingVoltage(t *testing.T) {
	root := t.TempDir()
	writeSupply(t, root, "BAT0", map[string]string{
		"type": "Battery", "capacity": "50", "charge_now": "4000000",
		"charge_full": "8000000", "current_now": "2000000", "voltage_now": "12000000",
		"status": "Discharging",
	})
	sample, err := NewReader(root).Read()
	if err != nil {
		t.Fatal(err)
	}
	if sample.EnergyNow != 48 || sample.EnergyFull != 96 || sample.PowerNow != 24 || sample.VoltageNow != 12 {
		t.Fatalf("unexpected converted values: %+v", sample)
	}
}
