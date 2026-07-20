# BT Stopwatch

A Linux battery-life benchmarking tool with background recording, CLI controls,
shutdown recovery, and a btop-inspired terminal dashboard.

<p align="center">
  <img
    src="docs/images/result-detail.png"
    alt="BT Stopwatch battery test result with discharge graph"
    width="100%"
  />
</p>

## Features

- Records battery discharge over time
- Runs through a detached background worker
- Interactive terminal dashboard
- Battery percentage and discharge graph
- Estimated drain rate and remaining runtime
- Test history with detailed result views
- Detects AC reconnection
- Recovers completed tests after a shutdown
- Configurable sampling intervals
- Stores data using the XDG state directory convention

## Installation

### Requirements

- Linux
- Go 1.26 or newer
- GNU Make

Clone and install the application:

```bash
git clone https://github.com/SULTE4/btStopwatch.git
cd btStopwatch

make test
make install
```

Make sure `~/.local/bin` is included in your `PATH`:

```bash
export PATH="$HOME/.local/bin:$PATH"
```

To make this permanent, add the command to your shell configuration file,
such as `~/.bashrc` or `~/.zshrc`.

## Quick start

Open the interactive dashboard:

```bash
btstopwatch
```

Or control a test directly through the CLI:

```bash
btstopwatch start
btstopwatch status
btstopwatch stop
btstopwatch results
```

Disconnect the AC adapter before starting a battery test. Starting at 100% is
recommended, but not required.

## Screenshots

### Dashboard

The dashboard displays the current battery state, elapsed time, drain rate,
power usage, remaining runtime, and discharge history.

<p align="center">
  <img
    src="docs/images/dashboard.png"
    alt="BT Stopwatch main dashboard"
    width="100%"
  />
</p>

### Result history

Previously recorded battery tests can be selected and opened from the result
history screen.

<p align="center">
  <img
    src="docs/images/results-history.png"
    alt="BT Stopwatch result history"
    width="100%"
  />
</p>

### Result details

Each result includes its duration, charge change, average drain rate, ending
reason, sampling information, and complete discharge graph.

<p align="center">
  <img
    src="docs/images/result-detail.png"
    alt="BT Stopwatch detailed battery test result"
    width="100%"
  />
</p>

## Sampling intervals

The available sampling presets are:

```text
5s, 15s, 30s, 1m, 2m, 3m, 5m, 10m
```

The default interval is `1m`.

Shorter intervals provide more detailed measurements but cause more frequent
state writes. Longer intervals reduce writes, but AC detection and shutdown
recovery may be delayed by up to one sampling interval.

## Data storage and recovery

Results are stored under:

```text
$XDG_STATE_HOME/btstopwatch
```

When `XDG_STATE_HOME` is not set, the fallback location is:

```text
~/.local/state/btstopwatch
```

The worker periodically saves durable battery samples. If the laptop shuts
down during a test, launch `btstopwatch` after reboot to recover the result
from the last saved sample.

## Development

Run the test suite:

```bash
make test
```

Build the project:

```bash
go build ./...
```

Run directly from the source:

```bash
go run ./cmd/btstopwatch
```

> Adjust the final command if the executable package uses a different path.

## Limitations

- Linux only
- Battery metrics depend on information exposed by the laptop and kernel
- Power and remaining-time estimates may fluctuate under changing workloads
- AC detection may be delayed according to the selected sampling interval
- Results from different laptops should not be compared without controlling
  screen brightness, workload, wireless connectivity, and power settings

## License

Add a license before distributing or accepting substantial external
contributions. The MIT License is a practical choice for a small open-source
CLI application.
