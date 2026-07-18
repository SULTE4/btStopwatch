package app

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/sulte4/btStopwatch/internal/engine"
	"github.com/sulte4/btStopwatch/internal/model"
	"github.com/sulte4/btStopwatch/internal/report"
	"github.com/sulte4/btStopwatch/internal/store"
	"github.com/sulte4/btStopwatch/internal/tui"
)

func Run(args []string, stdout, stderr io.Writer) error {
	root, err := store.DefaultRoot()
	if err != nil {
		return err
	}
	st := store.New(root)
	if err := st.Ensure(); err != nil {
		return err
	}
	powerRoot := os.Getenv("BTSTOPWATCH_POWER_DIR")
	if powerRoot == "" {
		powerRoot = "/sys/class/power_supply"
	}
	eng := engine.New(st, powerRoot)

	if len(args) > 0 && args[0] == "__worker" {
		if len(args) != 2 {
			return errors.New("invalid worker invocation")
		}
		return eng.RunWorker(args[1])
	}

	recovered, didRecover, err := eng.Recover()
	if err != nil {
		return fmt.Errorf("recover interrupted test: %w", err)
	}

	if len(args) == 0 {
		var result *model.Result
		if didRecover {
			result = &recovered
		}
		return tui.Run(eng, st, result)
	}

	switch args[0] {
	case "start":
		if didRecover {
			printRecovered(stdout, st, recovered)
			return nil
		}
		return runStart(eng, st, args[1:], stdout, stderr)
	case "status":
		if len(args) != 1 {
			return errors.New("usage: btstopwatch status")
		}
		if didRecover {
			printRecovered(stdout, st, recovered)
			return nil
		}
		return runStatus(eng, stdout)
	case "stop":
		if len(args) != 1 {
			return errors.New("usage: btstopwatch stop")
		}
		if didRecover {
			printRecovered(stdout, st, recovered)
			return nil
		}
		result, stopErr := eng.Stop()
		if stopErr != nil {
			return stopErr
		}
		fmt.Fprintf(stdout, "Stopped %s after %s. Report: %s\n",
			result.Session.ID, report.FormatDuration(result.Duration), st.ReportPath(result.Session.ID))
		return nil
	case "results":
		return runResults(st, args[1:], stdout)
	case "help", "-h", "--help":
		printHelp(stdout)
		return nil
	default:
		return fmt.Errorf("unknown command %q; run btstopwatch help", args[0])
	}
}

func runStart(eng *engine.Engine, st *store.Store, args []string, stdout, stderr io.Writer) error {
	config := st.LoadConfig()
	flags := flag.NewFlagSet("start", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.DurationVar(&config.Interval, "interval", config.Interval, "battery sample interval")
	flags.Float64Var(&config.RapidThresholdPerHour, "rapid-threshold", config.RapidThresholdPerHour, "rapid drain threshold in percent per hour")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("usage: btstopwatch start [--interval 1m] [--rapid-threshold 20]")
	}
	session, err := eng.Start(config)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Battery test %s is recording in the background from %.1f%%.\n", session.ID, session.StartCapacity)
	if session.StartCapacity < 99.5 {
		fmt.Fprintln(stdout, "Recommendation: begin at 100% for a full battery-life measurement.")
	}
	fmt.Fprintln(stdout, "The recorder will continue after this command and terminal exit.")
	return nil
}

func runStatus(eng *engine.Engine, stdout io.Writer) error {
	session, samples, running, err := eng.Current()
	if err != nil {
		return err
	}
	if !running {
		fmt.Fprintln(stdout, "No battery test is running.")
		return nil
	}
	current := session.StartCapacity
	rate := 0.0
	if len(samples) > 0 {
		current = samples[len(samples)-1].Capacity
		if len(samples) > 1 {
			first, last := samples[0], samples[len(samples)-1]
			if hours := last.Time.Sub(first.Time).Hours(); hours > 0 {
				rate = (first.Capacity - last.Capacity) / hours
				if rate < 0 {
					rate = 0
				}
			}
		}
	}
	fmt.Fprintf(stdout, "Session: %s\nState: recording\nCharge: %.1f%% -> %.1f%%\nElapsed: %s\nAverage drain: %.1f%%/hour\nSamples: %d\n",
		session.ID, session.StartCapacity, current, report.FormatDuration(time.Since(session.StartedAt)), rate, len(samples))
	return nil
}

func runResults(st *store.Store, args []string, stdout io.Writer) error {
	results, err := st.ListResults()
	if err != nil {
		return err
	}
	if len(args) > 1 {
		return errors.New("usage: btstopwatch results [session-id]")
	}
	if len(args) == 1 {
		for _, result := range results {
			if result.Session.ID == args[0] {
				_, err := fmt.Fprint(stdout, report.Text(result))
				return err
			}
		}
		return fmt.Errorf("result %q not found", args[0])
	}
	if len(results) == 0 {
		fmt.Fprintln(stdout, "No completed battery tests.")
		return nil
	}
	fmt.Fprintln(stdout, "SESSION                    START    END     DURATION   REASON")
	for _, result := range results {
		fmt.Fprintf(stdout, "%-26s %6.1f%% %6.1f%%  %s   %s\n",
			result.Session.ID, result.Session.StartCapacity, result.EndCapacity,
			report.FormatDuration(result.Duration), strings.ReplaceAll(result.EndReason, "_", " "))
	}
	return nil
}

func printRecovered(stdout io.Writer, st *store.Store, result model.Result) {
	fmt.Fprintf(stdout, "Recovered interrupted test %s. Estimated duration: %s.\nReport: %s\n",
		result.Session.ID, report.FormatDuration(result.Duration), st.ReportPath(result.Session.ID))
}

func printHelp(w io.Writer) {
	fmt.Fprintln(w, `btstopwatch measures laptop battery life in a detached recorder.

Usage:
  btstopwatch                         Open the interactive dashboard
  btstopwatch start [options]         Start recording and exit
  btstopwatch status                  Print the active test
  btstopwatch stop                    Stop and finalize the active test
  btstopwatch results [session-id]    List or print completed tests

Start options:
  --interval 1m             Sampling interval: 5s, 15s, 30s, 1m, 2m, 3m, 5m, or 10m
  --rapid-threshold 20      Rapid drain threshold in percent per hour`)
}
