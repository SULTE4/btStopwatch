# btStopwatch

A Linux battery-life recorder with a detached background worker, CLI controls, and a btop-inspired terminal dashboard.

## Build and install

~~~sh
make test
make install
~~~

Ensure ~/.local/bin is on PATH, then open the dashboard:

~~~sh
btstopwatch
~~~

Or start a test without keeping a terminal open:

~~~sh
btstopwatch start
btstopwatch status
btstopwatch stop
btstopwatch results
~~~

Sampling presets are `5s`, `15s`, `30s`, `1m`, `2m`, `3m`, `5m`, and `10m`; `1m` is the default. Longer intervals reduce durable log writes, but shutdown recovery and AC detection can be late by up to one interval. The dashboard plots the whole session against elapsed time on a fixed 0-100% scale and includes start/end clock times.

Disconnect AC before starting. Beginning at 100% is recommended but not required. When the laptop shuts down, run btstopwatch after reboot to recover the result from the final durable sample.

Results are stored under $XDG_STATE_HOME/btstopwatch, or ~/.local/state/btstopwatch when XDG_STATE_HOME is unset.
