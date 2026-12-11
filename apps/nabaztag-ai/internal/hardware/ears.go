package hardware

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	EarMin = 0
	EarMax = 16
)

type EarEvent struct {
	Left     int
	Right    int
	Manual   bool
	At       time.Time
}

type Ears interface {
	Move(ctx context.Context, left, right int) error
	Positions() (left int, right int, err error)
	Events() <-chan EarEvent
	Close() error
}

type FileEars struct {
	leftPath  string
	rightPath string

	mu       sync.Mutex
	left     *os.File
	right    *os.File
	curLeft  int
	curRight int
	target   bool

	events chan EarEvent
	done   chan struct{}
	once   sync.Once
}

func NewFileEars(leftPath, rightPath string) (*FileEars, error) {
	l, err := os.OpenFile(leftPath, os.O_RDWR, 0)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", leftPath, err)
	}
	r, err := os.OpenFile(rightPath, os.O_RDWR, 0)
	if err != nil {
		l.Close()
		return nil, fmt.Errorf("open %s: %w", rightPath, err)
	}
	e := &FileEars{
		leftPath:  leftPath,
		rightPath: rightPath,
		left:      l,
		right:     r,
		events:    make(chan EarEvent, 16),
		done:      make(chan struct{}),
	}
	lPos, rPos, err := e.Positions()
	if err != nil {
		e.Close()
		return nil, err
	}
	e.curLeft, e.curRight = lPos, rPos
	return e, nil
}

func clampEar(v int) int {
	if v < EarMin {
		return EarMin
	}
	if v > EarMax {
		return EarMax
	}
	return v
}

func (e *FileEars) writePos(f *os.File, v int) error {
	if _, err := f.WriteAt([]byte(strconv.Itoa(v)), 0); err != nil {
		return err
	}
	return nil
}

func (e *FileEars) readPos(f *os.File) (int, error) {
	buf := make([]byte, 16)
	n, err := f.ReadAt(buf, 0)
	if err != nil && n == 0 {
		return 0, err
	}
	v, err := strconv.Atoi(strings.TrimSpace(string(buf[:n])))
	if err != nil {
		return 0, fmt.Errorf("parse position %q: %w", string(buf[:n]), err)
	}
	return v, nil
}

func (e *FileEars) Move(ctx context.Context, left, right int) error {
	left, right = clampEar(left), clampEar(right)
	e.mu.Lock()
	defer e.mu.Unlock()
	e.target = true
	if err := e.writePos(e.left, left); err != nil {
		return fmt.Errorf("move left ear: %w", err)
	}
	if err := e.writePos(e.right, right); err != nil {
		return fmt.Errorf("move right ear: %w", err)
	}
	e.curLeft, e.curRight = left, right
	return nil
}

func (e *FileEars) Positions() (int, int, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	l, err := e.readPos(e.left)
	if err != nil {
		return 0, 0, fmt.Errorf("read left ear: %w", err)
	}
	r, err := e.readPos(e.right)
	if err != nil {
		return 0, 0, fmt.Errorf("read right ear: %w", err)
	}
	return l, r, nil
}

func (e *FileEars) Events() <-chan EarEvent { return e.events }

func (e *FileEars) WatchManual(ctx context.Context, interval time.Duration) {
	go func() {
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-e.done:
				return
			case <-t.C:
				l, r, err := e.Positions()
				if err != nil {
					continue
				}
				e.mu.Lock()
				manual := e.target && (l != e.curLeft || r != e.curRight)
				e.curLeft, e.curRight = l, r
				e.target = false
				e.mu.Unlock()
				if manual {
					select {
					case e.events <- EarEvent{Left: l, Right: r, Manual: true, At: time.Now()}:
					default:
					}
				}
			}
		}
	}()
}

func (e *FileEars) Close() error {
	e.once.Do(func() { close(e.done) })
	var err error
	if e.left != nil {
		err = e.left.Close()
	}
	if e.right != nil {
		if cerr := e.right.Close(); err == nil {
			err = cerr
		}
	}
	return err
}

type SimulatedEars struct {
	mu     sync.Mutex
	left   int
	right  int
	events chan EarEvent
	done   chan struct{}
	once   sync.Once
}

func NewSimulatedEars() *SimulatedEars {
	return &SimulatedEars{
		events: make(chan EarEvent, 16),
		done:   make(chan struct{}),
	}
}

func (s *SimulatedEars) Move(ctx context.Context, left, right int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.left, s.right = clampEar(left), clampEar(right)
	return nil
}

func (s *SimulatedEars) Positions() (int, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.left, s.right, nil
}

func (s *SimulatedEars) Events() <-chan EarEvent { return s.events }

func (s *SimulatedEars) Close() error {
	s.once.Do(func() { close(s.done) })
	return nil
}
