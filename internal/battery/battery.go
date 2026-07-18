package battery

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/sulte4/btStopwatch/internal/model"
)

var ErrNoBattery = errors.New("no battery found in /sys/class/power_supply")

type Reader struct {
	Root string
	Now  func() time.Time
}

func NewReader(root string) *Reader {
	return &Reader{Root: root, Now: time.Now}
}

type batteryData struct {
	capacity, energyNow, energyFull, powerNow, voltageNow float64
	status                                                string
}

func (r *Reader) Read() (model.Sample, error) {
	entries, err := os.ReadDir(r.Root)
	if err != nil {
		return model.Sample{}, fmt.Errorf("read power supplies: %w", err)
	}

	var batteries []batteryData
	onAC := false
	for _, entry := range entries {
		if !entry.IsDir() && entry.Type()&os.ModeSymlink == 0 {
			continue
		}
		dir := filepath.Join(r.Root, entry.Name())
		typ, _ := readString(filepath.Join(dir, "type"))
		if strings.EqualFold(typ, "Battery") {
			battery := readBattery(dir)
			batteries = append(batteries, battery)
			if strings.EqualFold(battery.status, "Charging") {
				onAC = true
			}
			continue
		}
		if readNumber(filepath.Join(dir, "online")) > 0 {
			onAC = true
		}
	}
	if len(batteries) == 0 {
		return model.Sample{}, ErrNoBattery
	}

	var capacity, weight, energyNow, energyFull, powerNow, voltageNow float64
	charging, discharging, full := false, false, false
	for _, b := range batteries {
		w := b.energyFull
		if w <= 0 {
			w = 1
		}
		capacity += b.capacity * w
		weight += w
		energyNow += b.energyNow
		energyFull += b.energyFull
		powerNow += b.powerNow
		voltageNow += b.voltageNow
		switch {
		case strings.EqualFold(b.status, "Charging"):
			charging = true
		case strings.EqualFold(b.status, "Discharging"):
			discharging = true
		case strings.EqualFold(b.status, "Full"):
			full = true
		}
	}
	capacity /= weight
	voltageNow /= float64(len(batteries))
	status := "Unknown"
	switch {
	case charging:
		status = "Charging"
	case discharging:
		status = "Discharging"
	case full:
		status = "Full"
	}
	return model.Sample{
		Time: r.Now(), Capacity: capacity, Status: status, OnAC: onAC,
		EnergyNow: energyNow, EnergyFull: energyFull, PowerNow: powerNow, VoltageNow: voltageNow,
	}, nil
}

func readBattery(dir string) batteryData {
	voltage := microToUnit(readNumber(filepath.Join(dir, "voltage_now")))
	energyNow := microToUnit(readNumber(filepath.Join(dir, "energy_now")))
	energyFull := microToUnit(readNumber(filepath.Join(dir, "energy_full")))
	powerNow := microToUnit(readNumber(filepath.Join(dir, "power_now")))

	// Charge/current supplies expose microamp-based units and need voltage
	// conversion before they can be combined with watt-based batteries.
	if energyNow == 0 && voltage > 0 {
		energyNow = microToUnit(readNumber(filepath.Join(dir, "charge_now"))) * voltage
	}
	if energyFull == 0 && voltage > 0 {
		energyFull = microToUnit(readNumber(filepath.Join(dir, "charge_full"))) * voltage
	}
	if powerNow == 0 && voltage > 0 {
		powerNow = microToUnit(readNumber(filepath.Join(dir, "current_now"))) * voltage
	}
	return batteryData{
		capacity: readNumber(filepath.Join(dir, "capacity")), energyNow: energyNow,
		energyFull: energyFull, powerNow: powerNow, voltageNow: voltage,
		status: readOr(filepath.Join(dir, "status"), "Unknown"),
	}
}

func readString(path string) (string, error) {
	b, err := os.ReadFile(path)
	return strings.TrimSpace(string(b)), err
}

func readOr(path, fallback string) string {
	v, err := readString(path)
	if err != nil || v == "" {
		return fallback
	}
	return v
}

func readNumber(path string) float64 {
	v, err := readString(path)
	if err != nil {
		return 0
	}
	n, _ := strconv.ParseFloat(v, 64)
	return n
}

func microToUnit(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v / 1_000_000
}
