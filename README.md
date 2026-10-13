<div align="center">

# BattBench

**Unplug. `battbench start`. Find out how long your battery really lasts.**

A Linux laptop battery benchmark with a detached recorder and a btop-inspired terminal dashboard.<br>
It measures from unplugging to shutdown and turns each run into a report with drain rate, rapid-drain periods, gaps and a chart.

![Linux](https://img.shields.io/badge/Linux-sysfs-FCC624?logo=linux&logoColor=black)
![Go](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white)
![TUI](https://img.shields.io/badge/TUI-Bubble%20Tea-ff5fd2)
![Tests](https://img.shields.io/badge/tests-go%20test-00ADD8?logo=go&logoColor=white)

<img src="docs/images/result-detail.png" alt="BattBench result detail: a 32 minute run from 59% to 50%, 16.9%/h drain, ended by AC connection, with the battery life chart" width="720">

</div>

---

## Why

The "3 h 12 min remaining" in your status bar is a guess based on the last few seconds. BattBench records the whole discharge, from unplugging until you stop it, plug back in, or the laptop dies. That gives you a number you can compare across power profiles, kernels, desktop environments and workloads.

## How it works

```
 battbench start
       │  spawns a detached worker (setsid), then exits
       ▼
 ┌─────────────────────────────┐    reads every interval
 │ recorder (background)       │ ◄──────────────────────  /sys/class/power_supply
 └──────────────┬──────────────┘                          capacity, energy, power,
                │ append + fsync each sample              voltage, AC online
                ▼
   ~/.local/state/battbench/sessions/<id>.jsonl
                │
                │  ends on: battbench stop │ AC plugged in │ shutdown
                ▼
   analyze  ──►  results/<id>.json + results/<id>.txt
                │
                ▼
   battbench results <id>   or the dashboard's Results tab
```

If the laptop shuts down mid-run, the next `battbench` command finds the interrupted session and finalizes it from the last sample that reached the disk.

A report looks like this:

```
BATTBENCH RESULT
Session:       20260719-223857-2eb7b4
Duration:      00:32:00
Charge:        59.0% -> 50.0%
End reason:    interrupted by AC connection
Average drain: 16.9%/hour
Samples:       33 (every 1m0s)
Rapid periods: 3
Sampling gaps: 0

BATTERY CHART (100% top, 0% bottom)
100% ┤
     │
 75% ┤
     │●••••●••••●••••●••••●••••●••••●
 50% ┤                               •••●••••●••••●••••●••••●
  0% ┤
     └────────────────────────────────────────────────────────
      0m                         16m                       32m
```

## Features

- **Real battery life.** Measures the whole discharge instead of trusting an instant time-remaining estimate.
- **Close the terminal.** The recorder is a detached process, so the run keeps going after you exit.
- **Survives the shutdown.** Every sample is synced to disk. A run that ends with the battery dying is recovered and marked as estimated.
- **Stops by itself.** Plugging in AC ends the run with reason "interrupted by AC connection".
- **Spots abnormal drain.** Periods above a configurable %/hour threshold are listed as rapid drain.
- **Honest about gaps.** Suspend and missed samples show up as gaps instead of being blended into the data.
- **Dashboard or CLI.** A btop-style TUI with Vim keys, or plain `start` / `status` / `stop` / `results` commands for scripts.
- **Multi-battery aware.** Combines all batteries, weighted by capacity. Works with both energy-based and charge-based sysfs drivers.

## Quick start

**1. Build and install** (Go 1.26.4+ and GNU Make)

```sh
git clone https://github.com/SULTE4/BattBench.git
cd BattBench
make test
make install          # installs to ~/.local/bin
```

Make sure `~/.local/bin` is on your `PATH`, or install elsewhere with `make install PREFIX=/usr/local`.

**2. Charge to 100%, then unplug.**

**3. Start a run**

```sh
battbench start
```

**4. Use the laptop as usual.** Check on it with `battbench status`, or open the dashboard with `battbench`.

**5. Read the result** after you stop it, plug in, or the laptop shuts down:

```sh
battbench results
battbench results 20260719-223857-2eb7b4
```

## Commands

| Command | What it does |
|---|---|
| `battbench` | Open the interactive dashboard |
| `battbench start [options]` | Start a detached benchmark and exit |
| `battbench status` | Show the active run: charge, elapsed time, average drain, samples |
| `battbench stop` | Stop and finalize the active run |
| `battbench results [session-id]` | List finished runs, or print one report |
| `battbench help` | Show usage |

| Option for `start` | Default | Meaning |
|---|---|---|
| `--interval` | `1m` | Sampling interval: `5s`, `15s`, `30s`, `1m`, `2m`, `3m`, `5m` or `10m` |
| `--rapid-threshold` | `20` | Drain above this many %/hour counts as rapid |

Short intervals give finer detail but write to disk more often. Long intervals mean AC detection and the shutdown estimate can be up to one interval late.

## Dashboard keys

| Key | Action |
|---|---|
| `s` | Start a benchmark |
| `x` | Stop the running benchmark (asks to confirm) |
| `r` | Results history |
| `c` | Settings (interval, rapid threshold) |
| `Tab` / `l`, `Shift+Tab` / `h` | Move between menu items |
| `j` / `k` or arrows | Move in lists |
| `Enter` | Open a result |
| `Esc` / `Backspace` | Back |
| `q` / `Ctrl+C` | Quit (a running benchmark keeps recording) |

## Where data lives

| Path | Contents |
|---|---|
| `$BATTBENCH_STATE_DIR` | Overrides everything below |
| `$XDG_STATE_HOME/battbench` | Default when `XDG_STATE_HOME` is set |
| `~/.local/state/battbench` | Default otherwise |
| `.../sessions/<id>.jsonl` | Raw samples, one JSON object per line |
| `.../results/<id>.json`, `<id>.txt` | Finished result and the readable report |
| `.../worker.log` | Recorder log |

For tests or odd hardware, `BATTBENCH_POWER_DIR` points BattBench at a different power-supply directory than `/sys/class/power_supply`.

## Troubleshooting

<details>
<summary><b>Power, voltage or remaining time show 0 or <code>--</code></b></summary>

BattBench only reports what the firmware and kernel expose. Check what your laptop provides:

```sh
ls /sys/class/power_supply/BAT*/
cat /sys/class/power_supply/BAT*/{capacity,power_now,energy_now,charge_now,voltage_now} 2>/dev/null
```
</details>

<details>
<summary><b>The run ended later than I unplugged / the laptop died</b></summary>

AC detection and the shutdown estimate depend on the sampling interval. With `--interval 10m` they can be up to 10 minutes late. Use `1m` or shorter when the end time matters.
</details>

<details>
<summary><b>Results from two runs don't compare well</b></summary>

Start both near 100% and keep brightness, workload, networking and the power profile the same. Suspends show up as gaps in the report.
</details>

## Development

```sh
make build    # ./battbench
make test     # go test ./...
make clean
```

```
BattBench/
├── main.go
└── internal/
    ├── app/       # CLI commands and flags
    ├── battery/   # sysfs reader, multi-battery and charge/energy units
    ├── engine/    # detached worker, start/stop, shutdown recovery
    ├── store/     # state dir, atomic writes, sample log
    ├── analyze/   # average drain, rapid periods, gaps, ASCII chart
    ├── report/    # plain-text report
    ├── model/     # sessions, samples, results, config
    └── tui/       # Bubble Tea dashboard
```

## Roadmap

- [ ] Compare two runs side by side
- [ ] Export results to CSV
- [ ] Prebuilt release binaries
- [ ] macOS support
