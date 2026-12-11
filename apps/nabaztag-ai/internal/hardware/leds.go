package hardware

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type LEDState int

const (
	StateOff LEDState = iota
	StateIdle
	StateListen
	StateThink
	StateSpeak
	StateError
)

func (s LEDState) String() string {
	switch s {
	case StateIdle:
		return "idle"
	case StateListen:
		return "listen"
	case StateThink:
		return "think"
	case StateSpeak:
		return "speak"
	case StateError:
		return "error"
	default:
		return "off"
	}
}

type rgb struct{ r, g, b uint8 }

var stateColors = map[LEDState]struct {
	color rgb
	anim  string
}{
	StateOff:    {rgb{0, 0, 0}, "solid"},
	StateIdle:   {rgb{0, 0, 40}, "breathe"},
	StateListen: {rgb{0, 0, 255}, "pulse"},
	StateThink:  {rgb{255, 140, 0}, "pulse"},
	StateSpeak:  {rgb{0, 255, 0}, "pulse"},
	StateError:  {rgb{255, 0, 0}, "blink"},
}

type LEDs interface {
	SetState(ctx context.Context, s LEDState)
	SetRGB(r, g, b uint8)
	Off()
	Close() error
}

type SysfsLEDs struct {
	paths  [3]string
	mu     sync.Mutex
	cur    rgb
	cancel context.CancelFunc
	done   chan struct{}
	once   sync.Once
}

func discoverLEDBase(dir string) (red, green, blue string, err error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", "", "", fmt.Errorf("read %s: %w", dir, err)
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	lower := func(s string) string { return strings.ToLower(s) }
	for _, n := range names {
		ln := lower(n)
		switch {
		case strings.Contains(ln, "red"):
			red = filepath.Join(dir, n)
		case strings.Contains(ln, "green"):
			green = filepath.Join(dir, n)
		case strings.Contains(ln, "blue"):
			blue = filepath.Join(dir, n)
		}
	}
	if red == "" || green == "" || blue == "" {
		return "", "", "", fmt.Errorf("no red/green/blue LEDs found in %s (have: %v)", dir, names)
	}
	return red, green, blue, nil
}

func NewSysfsLEDs(dir string) (*SysfsLEDs, error) {
	r, g, b, err := discoverLEDBase(dir)
	if err != nil {
		return nil, err
	}
	return &SysfsLEDs{
		paths: [3]string{r, g, b},
		done:  make(chan struct{}),
	}, nil
}

func (l *SysfsLEDs) writeBrightness(path string, v uint8) error {
	b := []byte(strconv.Itoa(int(v)))
	return os.WriteFile(filepath.Join(path, "brightness"), b, 0o644)
}

func (l *SysfsLEDs) apply(c rgb) error {
	for i, v := range []uint8{c.r, c.g, c.b} {
		if err := l.writeBrightness(l.paths[i], v); err != nil {
			return fmt.Errorf("write %s: %w", l.paths[i], err)
		}
	}
	return nil
}

func (l *SysfsLEDs) SetRGB(r, g, b uint8) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.cur = rgb{r, g, b}
	_ = l.apply(l.cur)
}

func (l *SysfsLEDs) Off() {
	if l.cancel != nil {
		l.cancel()
		l.cancel = nil
	}
	l.SetRGB(0, 0, 0)
}

func (l *SysfsLEDs) SetState(ctx context.Context, s LEDState) {
	l.mu.Lock()
	if l.cancel != nil {
		l.cancel()
	}
	cfg, ok := stateColors[s]
	if !ok {
		cfg = stateColors[StateOff]
	}
	l.cur = cfg.color
	actx, cancel := context.WithCancel(ctx)
	l.cancel = cancel
	l.mu.Unlock()

	go l.animate(actx, cfg.color, cfg.anim)
}

func (l *SysfsLEDs) animate(ctx context.Context, base rgb, mode string) {
	t := time.NewTicker(50 * time.Millisecond)
	defer t.Stop()
	start := time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case <-l.done:
			return
		case now := <-t.C:
			elapsed := now.Sub(start).Seconds()
			var f float64
			switch mode {
			case "solid":
				f = 1
			case "blink":
				if math.Mod(elapsed, 1.0) < 0.5 {
					f = 1
				} else {
					f = 0
				}
			case "pulse":
				f = 0.5 + 0.5*math.Sin(2*math.Pi*elapsed*1.5)
			case "breathe":
				f = 0.25 + 0.25*math.Sin(2*math.Pi*elapsed*0.4)
			default:
				f = 1
			}
			l.mu.Lock()
			c := rgb{
				r: uint8(float64(base.r) * f),
				g: uint8(float64(base.g) * f),
				b: uint8(float64(base.b) * f),
			}
			l.cur = c
			_ = l.apply(c)
			l.mu.Unlock()
		}
	}
}

func (l *SysfsLEDs) Close() error {
	l.once.Do(func() { close(l.done) })
	l.Off()
	return nil
}

type SimulatedLEDs struct {
	mu  sync.Mutex
	cur rgb
}

func NewSimulatedLEDs() *SimulatedLEDs { return &SimulatedLEDs{} }

func (s *SimulatedLEDs) SetState(ctx context.Context, st LEDState) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if cfg, ok := stateColors[st]; ok {
		s.cur = cfg.color
	}
}

func (s *SimulatedLEDs) SetRGB(r, g, b uint8) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cur = rgb{r, g, b}
}

func (s *SimulatedLEDs) Off() { s.SetRGB(0, 0, 0) }

func (s *SimulatedLEDs) Close() error { s.Off(); return nil }
