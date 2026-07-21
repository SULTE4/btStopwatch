# BattBench

**BattBench is a Linux laptop battery benchmark with a terminal dashboard.** It measures real-world battery life from unplugging to shutdown, records battery telemetry in a detached background process, and turns each run into a durable report with discharge rate, rapid-drain periods, sampling gaps, and a battery chart.

Use BattBench to compare power profiles, kernels, desktop environments, hardware changes, or everyday workloads with repeatable battery benchmark runs.

## Why BattBench?

- **Benchmark real battery life** instead of relying on an instant time-remaining estimate.
- **Close the terminal safely** while the detached recorder continues sampling.
- **Recover shutdown results** from the final durable sample after the laptop powers off.
- **Spot abnormal drain** with configurable rapid-discharge detection.
- **See suspend and sampling gaps** instead of silently treating them as normal data.
- **Review past runs** in a btop-inspired terminal UI or plain-text reports.
- **Read Linux battery telemetry** including charge, power, voltage, and multi-battery capacity.

## Screenshots

### Dashboard

The dashboard shows the current battery state, elapsed time, drain rate, power usage, estimated remaining runtime, and discharge history.

<p align="center">
  <img
    src="docs/images/dashboard.png"
    alt="BattBench terminal dashboard with battery statistics and discharge history"
    width="100%"
  />
</p>

### Results history

Browse completed benchmark runs and open a saved result for detailed analysis.

<p align="center">
  <img
    src="docs/images/results-history.png"
    alt="BattBench results history showing completed battery benchmarks"
    width="100%"
  />
</p>

### Result details

Each result summarizes runtime, charge change, average drain, completion reason, sampling information, and the full discharge graph.

<p align="center">
  <img
    src="docs/images/result-detail.png"
    alt="BattBench benchmark result with battery-life discharge graph"
    width="100%"
  />
</p>

## How it works

1. BattBench reads battery and AC data from Linux sysfs at `/sys/class/power_supply`.
2. Starting a benchmark launches a detached recorder, so the benchmark survives terminal exit.
3. Samples are synced to disk throughout the run for shutdown-safe recovery.
4. The benchmark ends when you stop it, reconnect AC power, or the laptop shuts down.
5. BattBench calculates runtime, average drain, rapid-drain periods, gaps, and a discharge chart.

For the most comparable results, begin near 100%, disconnect AC power, and use the same workload and power settings for every run.

## Requirements

- Linux with battery information exposed through `/sys/class/power_supply`
- Go 1.26.4 or newer to build from source
- GNU Make for the provided build commands

## Build and install

After renaming the GitHub repository to `BattBench`, clone and install it with:

```sh
git clone https://github.com/SULTE4/BattBench.git
cd BattBench
make test
make install
```

The default install location is `~/.local/bin`. Make sure it is on your `PATH`, then launch the dashboard:

```sh
battbench
```

Install somewhere else by overriding `PREFIX`:

```sh
make install PREFIX=/usr/local
```

## Quick start

Run a benchmark without keeping the terminal UI open:

```sh
battbench start
battbench status
battbench stop
battbench results
```

Start with a different sampling interval or rapid-drain threshold:

```sh
battbench start --interval 30s --rapid-threshold 25
```

Sampling presets are `5s`, `15s`, `30s`, `1m`, `2m`, `3m`, `5m`, and `10m`; the default is `1m`. Short intervals give finer detail and produce more disk writes. Long intervals reduce writes, but AC detection and the final shutdown estimate can be late by up to one interval.

## Commands

| Command | Purpose |
| --- | --- |
| `battbench` | Open the interactive terminal dashboard |
| `battbench start [options]` | Start a detached battery benchmark |
| `battbench status` | Show the active benchmark and current drain rate |
| `battbench stop` | Stop and finalize the active benchmark |
| `battbench results [session-id]` | List saved runs or print one report |
| `battbench help` | Show CLI usage |

The dashboard supports keyboard and Vim-style navigation. Its battery chart uses a fixed 0–100% scale and plots the full session against elapsed time, including start and end clock times.

## Results and data

Each completed benchmark stores structured JSON data and a readable text report. Reports include:

- benchmark duration and start/end charge
- completion reason and whether shutdown recovery estimated the end
- average discharge rate in percent per hour
- rapid-drain periods and suspend/sample gaps
- sample count, interval, and a terminal battery chart

BattBench stores state under `$XDG_STATE_HOME/battbench`, or `~/.local/state/battbench` when `XDG_STATE_HOME` is unset. Set `BATTBENCH_STATE_DIR` to use a custom location.

## Limitations

- BattBench currently supports Linux only.
- Available metrics depend on what the laptop firmware and kernel expose through sysfs.
- Power draw and remaining-runtime estimates fluctuate as workloads change.
- AC detection and shutdown recovery can be delayed by one sampling interval.
- Meaningful comparisons require consistent brightness, workload, networking, and power settings.

## Development

```sh
make build
make test
make clean
```

The project is organized into focused packages for Linux battery telemetry, detached recording, durable storage, analysis, reporting, and the terminal UI under `internal/`.
