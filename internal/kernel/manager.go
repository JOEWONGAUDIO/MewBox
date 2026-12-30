package kernel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// State is a single durable commit. The subscription and selected route must
// never be restored from different generations after a crash.
type State struct {
	Engine   Engine `json:"engine"`
	Selected string `json:"selected"`
	Raw      []byte `json:"subscription"`
}

type Manager struct {
	Dir, BinDir    string
	Mixed, Control int
	// LAN mode requires a single allowed lab origin. The controller stays local.
	LAN        bool
	OriginPort int
	Probe      func(ctx context.Context, proxyAddr, expectedNode string) error

	mu     sync.Mutex
	active *process
	state  State
}

type Status struct {
	Engine            Engine
	Selected, Version string
	PID               int
}

func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.active == nil {
		return Status{}
	}
	select {
	case <-m.active.done:
		return Status{}
	default:
	}
	return Status{m.state.Engine, m.state.Selected, m.active.version, m.active.cmd.Process.Pid}
}

func (m *Manager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.active.stop()
	m.active = nil
	m.state = State{}
}

func (m *Manager) proxyAddr() string { return fmt.Sprintf("127.0.0.1:%d", m.Mixed) }
func (m *Manager) statePath() string { return filepath.Join(m.Dir, "last-good.json") }

func (m *Manager) Restore(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	b, err := os.ReadFile(m.statePath())
	if err != nil {
		return err
	}
	var s State
	if err = json.Unmarshal(b, &s); err != nil {
		return err
	}
	return m.activate(ctx, s)
}

func (m *Manager) Activate(ctx context.Context, s State) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	s.Raw = append([]byte(nil), s.Raw...)
	return m.activate(ctx, s)
}

// RollbackError means the old route has been brought back and probed.
// A failed rollback is a separate fatal error, never reported as recovered.
type RollbackError struct{ Cause error }

func (e *RollbackError) Error() string { return "restored previous route after: " + e.Cause.Error() }
func (e *RollbackError) Unwrap() error { return e.Cause }

func (m *Manager) activate(ctx context.Context, next State) error {
	if m.LAN && m.OriginPort == 0 {
		return errors.New("LAN requires restricted lab routing")
	}
	if m.Probe == nil {
		return errors.New("missing traffic probe")
	}
	if err := os.MkdirAll(m.Dir, 0700); err != nil {
		return err
	}
	c, err := m.prepare(ctx, next)
	if err != nil {
		return fmt.Errorf("preflight: %w", err)
	}
	if err = ctx.Err(); err != nil {
		os.RemoveAll(c.dir)
		return err
	}
	previous := m.state
	wasRunning := m.active != nil
	m.active.stop()
	m.active = nil
	if err = m.boot(ctx, c, next, true); err == nil {
		return nil
	}
	if !wasRunning {
		return err
	}
	return m.rollback(previous, err)
}

func (m *Manager) boot(ctx context.Context, c candidate, next State, commit bool) error {
	p, err := c.start(ctx, next.Selected)
	if err != nil {
		return err
	}
	if err = m.Probe(ctx, m.proxyAddr(), next.Selected); err != nil {
		p.stop()
		return fmt.Errorf("traffic probe: %w", err)
	}
	if commit {
		if err = m.persist(next); err != nil {
			p.stop()
			return err
		}
	}
	m.active, m.state = p, next
	return nil
}

func (m *Manager) rollback(previous State, cause error) error {
	// A canceled management request must not prevent recovery.
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	old, err := m.prepare(ctx, previous)
	if err == nil {
		err = m.boot(ctx, old, previous, false)
	}
	if err != nil {
		return fmt.Errorf("switch failed (%v), rollback failed: %w", cause, err)
	}
	return &RollbackError{cause}
}

// Select changes only the active policy, not the core or its listening port.
func (m *Manager) Select(ctx context.Context, node string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.active == nil {
		return errors.New("no active process")
	}
	next := m.state
	next.Selected = node
	if _, err := Parse(next.Raw, node); err != nil {
		return err
	}
	err := m.active.selectNode(ctx, node)
	if err == nil {
		err = m.Probe(ctx, m.proxyAddr(), node)
	}
	if err == nil {
		err = m.persist(next)
	}
	if err != nil {
		m.active.stop()
		m.active = nil
		return m.rollback(m.state, err)
	}
	m.state = next
	return nil
}

func (m *Manager) persist(s State) error {
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return WriteAtomic(m.statePath(), b)
}

// WriteAtomic stages a private file on the same filesystem before replacement.
func WriteAtomic(name string, b []byte) error {
	f, err := os.CreateTemp(filepath.Dir(name), ".pending-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Rename(f.Name(), name); err != nil {
		return err
	}
	if d, e := os.Open(filepath.Dir(name)); e == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}
