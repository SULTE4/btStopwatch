package engine

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"github.com/sulte4/btStopwatch/internal/analyze"
	"github.com/sulte4/btStopwatch/internal/battery"
	"github.com/sulte4/btStopwatch/internal/model"
	"github.com/sulte4/btStopwatch/internal/report"
	"github.com/sulte4/btStopwatch/internal/store"
)

type Engine struct {
	Store     *store.Store
	PowerRoot string
	Now       func() time.Time
}

func New(st *store.Store, powerRoot string) *Engine {
	return &Engine{Store: st, PowerRoot: powerRoot, Now: time.Now}
}

func (e *Engine) Start(config model.Config) (model.Session, error) {
	if _, err := e.Store.LoadActive(); err == nil {
		return model.Session{}, errors.New("a battery test already exists; use status or stop")
	} else if !errors.Is(err, store.ErrNoActiveSession) {
		return model.Session{}, err
	}
	sample, err := battery.NewReader(e.PowerRoot).Read()
	if err != nil {
		return model.Session{}, err
	}
	if sample.OnAC {
		return model.Session{}, errors.New("disconnect AC power before starting a battery test")
	}
	if !model.IsSampleInterval(config.Interval) {
		return model.Session{}, errors.New("sample interval must be one of: 5s, 15s, 30s, 1m, 2m, 3m, 5m, 10m")
	}
	if config.RapidThresholdPerHour <= 0 {
		return model.Session{}, errors.New("rapid-drain threshold must be greater than zero")
	}
	id := sessionID(e.Now())
	session := model.Session{
		ID: id, StartedAt: sample.Time, StartCapacity: sample.Capacity,
		Interval: config.Interval, RapidThresholdPerHour: config.RapidThresholdPerHour,
	}
	if err := e.Store.SaveActive(session); err != nil {
		return model.Session{}, err
	}
	_ = os.Remove(e.stopRequestPath())

	exe, err := os.Executable()
	if err != nil {
		e.Store.ClearActive()
		return model.Session{}, err
	}
	logFile, err := os.OpenFile(e.Store.LogPath(), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		e.Store.ClearActive()
		return model.Session{}, err
	}
	defer logFile.Close()
	null, err := os.OpenFile(os.DevNull, os.O_RDONLY, 0)
	if err != nil {
		e.Store.ClearActive()
		return model.Session{}, err
	}
	defer null.Close()

	cmd := exec.Command(exe, "__worker", id)
	cmd.Stdin = null
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.Env = append(os.Environ(),
		"BTSTOPWATCH_STATE_DIR="+e.Store.Root,
		"BTSTOPWATCH_POWER_DIR="+e.PowerRoot,
	)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		e.Store.ClearActive()
		return model.Session{}, fmt.Errorf("start recorder: %w", err)
	}
	_ = cmd.Process.Release()

	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		running, lockErr := e.Store.WorkerRunning()
		samples, sampleErr := e.Store.LoadSamples(id)
		if lockErr == nil && sampleErr == nil && running && len(samples) > 0 {
			active, _ := e.Store.LoadActive()
			return active, nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	e.Store.ClearActive()
	return model.Session{}, fmt.Errorf("recorder did not become ready; inspect %s", e.Store.LogPath())
}

func (e *Engine) RunWorker(id string) error {
	lock, err := e.Store.AcquireWorkerLock()
	if err != nil {
		return fmt.Errorf("another recorder is already running: %w", err)
	}
	defer lock.Close()

	session, err := e.Store.LoadActive()
	if err != nil {
		return err
	}
	if session.ID != id {
		return fmt.Errorf("active session is %s, not %s", session.ID, id)
	}
	session.PID = os.Getpid()
	if err := e.Store.SaveActive(session); err != nil {
		return err
	}

	reader := battery.NewReader(e.PowerRoot)
	if err := e.record(reader, session); err != nil {
		return e.finalize(session, model.EndUnexpectedShutdown, false)
	}

	ticker := time.NewTicker(session.Interval)
	defer ticker.Stop()
	signals := make(chan os.Signal, 1)
	signalNotify(signals)
	defer signalStop(signals)

	for {
		select {
		case <-ticker.C:
			sample, readErr := reader.Read()
			if readErr != nil {
				fmt.Fprintf(os.Stderr, "%s battery read failed: %v\n", time.Now().Format(time.RFC3339), readErr)
				continue
			}
			if err := e.Store.AppendSample(session.ID, sample); err != nil {
				return err
			}
			if sample.OnAC {
				return e.finalize(session, model.EndACConnected, false)
			}
		case <-signals:
			reason := model.EndUnexpectedShutdown
			if _, err := os.Stat(e.stopRequestPath()); err == nil {
				reason = model.EndManual
			}
			if sample, readErr := reader.Read(); readErr == nil {
				_ = e.Store.AppendSample(session.ID, sample)
			}
			return e.finalize(session, reason, false)
		}
	}
}

func (e *Engine) record(reader *battery.Reader, session model.Session) error {
	sample, err := reader.Read()
	if err != nil {
		return err
	}
	if err := e.Store.AppendSample(session.ID, sample); err != nil {
		return err
	}
	if sample.OnAC {
		return errors.New("AC connected before first sample")
	}
	return nil
}

func (e *Engine) Stop() (model.Result, error) {
	session, err := e.Store.LoadActive()
	if err != nil {
		return model.Result{}, err
	}
	running, err := e.Store.WorkerRunning()
	if err != nil {
		return model.Result{}, err
	}
	if !running {
		result, recovered, recoverErr := e.Recover()
		if recoverErr != nil {
			return model.Result{}, recoverErr
		}
		if recovered {
			return result, nil
		}
		return model.Result{}, store.ErrNoActiveSession
	}
	if err := os.WriteFile(e.stopRequestPath(), []byte("stop\n"), 0o600); err != nil {
		return model.Result{}, err
	}
	if err := syscall.Kill(session.PID, syscall.SIGTERM); err != nil {
		return model.Result{}, err
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		result, loadErr := e.Store.LoadResult(session.ID)
		if loadErr == nil {
			return result, nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return model.Result{}, errors.New("recorder did not stop within 5 seconds")
}

func (e *Engine) Recover() (model.Result, bool, error) {
	session, err := e.Store.LoadActive()
	if errors.Is(err, store.ErrNoActiveSession) {
		return model.Result{}, false, nil
	}
	if err != nil {
		return model.Result{}, false, err
	}
	running, err := e.Store.WorkerRunning()
	if err != nil {
		return model.Result{}, false, err
	}
	if running {
		return model.Result{}, false, nil
	}
	samples, err := e.Store.LoadSamples(session.ID)
	if err != nil {
		return model.Result{}, false, err
	}
	result := analyze.BuildResult(session, samples, model.EndUnexpectedShutdown, true)
	if err := e.Store.SaveResult(result, report.Text(result)); err != nil {
		return model.Result{}, false, err
	}
	return result, true, nil
}

func (e *Engine) Current() (model.Session, []model.Sample, bool, error) {
	session, err := e.Store.LoadActive()
	if errors.Is(err, store.ErrNoActiveSession) {
		return model.Session{}, nil, false, nil
	}
	if err != nil {
		return model.Session{}, nil, false, err
	}
	running, err := e.Store.WorkerRunning()
	if err != nil {
		return model.Session{}, nil, false, err
	}
	samples, err := e.Store.LoadSamples(session.ID)
	return session, samples, running, err
}

func (e *Engine) finalize(session model.Session, reason string, estimated bool) error {
	samples, err := e.Store.LoadSamples(session.ID)
	if err != nil {
		return err
	}
	result := analyze.BuildResult(session, samples, reason, estimated)
	if err := e.Store.SaveResult(result, report.Text(result)); err != nil {
		return err
	}
	_ = os.Remove(e.stopRequestPath())
	return nil
}

func (e *Engine) stopRequestPath() string {
	return filepath.Join(e.Store.Root, "stop.request")
}

func sessionID(now time.Time) string {
	var suffix [3]byte
	if _, err := io.ReadFull(rand.Reader, suffix[:]); err != nil {
		return now.Format("20060102-150405")
	}
	return now.Format("20060102-150405") + "-" + hex.EncodeToString(suffix[:])
}
