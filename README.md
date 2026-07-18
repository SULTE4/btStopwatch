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

Disconnect AC before starting. Beginning at 100% is recommended but not required. When the laptop shuts down, run btstopwatch after reboot to recover the result from the final durable sample.

Results are stored under $XDG_STATE_HOME/btstopwatch, or ~/.local/state/btstopwatch when XDG_STATE_HOME is unset.
