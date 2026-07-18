package store

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"

	"golang.org/x/sys/unix"

	"github.com/sulte4/btStopwatch/internal/model"
)

var ErrNoActiveSession = errors.New("no active battery test")

type Store struct {
	Root string
}

func DefaultRoot() (string, error) {
	if root := os.Getenv("BTSTOPWATCH_STATE_DIR"); root != "" {
		return root, nil
	}
	if root := os.Getenv("XDG_STATE_HOME"); root != "" {
		return filepath.Join(root, "btstopwatch"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "state", "btstopwatch"), nil
}

func New(root string) *Store {
	return &Store{Root: root}
}

func (s *Store) Ensure() error {
	for _, dir := range []string{s.Root, s.sessionsDir(), s.resultsDir()} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) ActivePath() string { return filepath.Join(s.Root, "active.json") }
func (s *Store) LockPath() string   { return filepath.Join(s.Root, "worker.lock") }
func (s *Store) LogPath() string    { return filepath.Join(s.Root, "worker.log") }
func (s *Store) ReportPath(id string) string {
	return filepath.Join(s.resultsDir(), id+".txt")
}
func (s *Store) samplePath(id string) string {
	return filepath.Join(s.sessionsDir(), id+".jsonl")
}
func (s *Store) resultPath(id string) string {
	return filepath.Join(s.resultsDir(), id+".json")
}
func (s *Store) sessionsDir() string { return filepath.Join(s.Root, "sessions") }
func (s *Store) resultsDir() string  { return filepath.Join(s.Root, "results") }

func (s *Store) SaveActive(session model.Session) error {
	if err := s.Ensure(); err != nil {
		return err
	}
	return writeJSONAtomic(s.ActivePath(), session)
}

func (s *Store) LoadActive() (model.Session, error) {
	var session model.Session
	if err := readJSON(s.ActivePath(), &session); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return session, ErrNoActiveSession
		}
		return session, err
	}
	return session, nil
}

func (s *Store) ClearActive() error {
	err := os.Remove(s.ActivePath())
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (s *Store) AppendSample(id string, sample model.Sample) error {
	if err := s.Ensure(); err != nil {
		return err
	}
	f, err := os.OpenFile(s.samplePath(id), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := json.NewEncoder(f).Encode(sample); err != nil {
		return err
	}
	return f.Sync()
}

func (s *Store) LoadSamples(id string) ([]model.Sample, error) {
	f, err := os.Open(s.samplePath(id))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()
	var samples []model.Sample
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 4096), 1024*1024)
	for scanner.Scan() {
		var sample model.Sample
		if json.Unmarshal(scanner.Bytes(), &sample) == nil {
			samples = append(samples, sample)
		}
	}
	return samples, scanner.Err()
}

func (s *Store) SaveResult(result model.Result, text string) error {
	if err := s.Ensure(); err != nil {
		return err
	}
	if err := writeJSONAtomic(s.resultPath(result.Session.ID), result); err != nil {
		return err
	}
	if err := writeAtomic(s.ReportPath(result.Session.ID), []byte(text), 0o600); err != nil {
		return err
	}
	return s.ClearActive()
}

func (s *Store) LoadResult(id string) (model.Result, error) {
	var result model.Result
	if err := readJSON(s.resultPath(id), &result); err != nil {
		return result, err
	}
	return result, nil
}

func (s *Store) ListResults() ([]model.Result, error) {
	entries, err := os.ReadDir(s.resultsDir())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	results := make([]model.Result, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		var result model.Result
		if readJSON(filepath.Join(s.resultsDir(), entry.Name()), &result) == nil {
			results = append(results, result)
		}
	}
	sort.Slice(results, func(i, j int) bool {
		return results[i].Session.StartedAt.After(results[j].Session.StartedAt)
	})
	return results, nil
}

func (s *Store) LoadConfig() model.Config {
	config := model.DefaultConfig()
	_ = readJSON(filepath.Join(s.Root, "config.json"), &config)
	if config.Interval <= 0 {
		config.Interval = model.DefaultConfig().Interval
	}
	if config.RapidThresholdPerHour <= 0 {
		config.RapidThresholdPerHour = model.DefaultConfig().RapidThresholdPerHour
	}
	return config
}

func (s *Store) SaveConfig(config model.Config) error {
	if err := s.Ensure(); err != nil {
		return err
	}
	return writeJSONAtomic(filepath.Join(s.Root, "config.json"), config)
}

func (s *Store) AcquireWorkerLock() (*os.File, error) {
	if err := s.Ensure(); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(s.LockPath(), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func (s *Store) WorkerRunning() (bool, error) {
	f, err := s.AcquireWorkerLock()
	if err == nil {
		_ = unix.Flock(int(f.Fd()), unix.LOCK_UN)
		f.Close()
		return false, nil
	}
	if errors.Is(err, unix.EWOULDBLOCK) || errors.Is(err, unix.EAGAIN) {
		return true, nil
	}
	return false, err
}

func writeJSONAtomic(path string, value any) error {
	b, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(path, append(b, '\n'), 0o600)
}

func writeAtomic(path string, data []byte, mode os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

func readJSON(path string, out any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := json.NewDecoder(f).Decode(out); err != nil {
		if errors.Is(err, io.EOF) {
			return fmt.Errorf("%s is empty", path)
		}
		return err
	}
	return nil
}
