package hardware

import (
	"context"
	"os"
	"time"
)

type Config struct {
	Simulate     bool
	EarLeftPath  string
	EarRightPath string
	LEDsDir      string
	ButtonPin    string
}

func ConfigFromEnv() Config {
	get := func(key, def string) string {
		if v := os.Getenv(key); v != "" {
			return v
		}
		return def
	}
	return Config{
		Simulate:     os.Getenv("NABAZTAG_SIMULATE") == "1",
		EarLeftPath:  get("NABAZTAG_EAR_LEFT", "/dev/ear0"),
		EarRightPath: get("NABAZTAG_EAR_RIGHT", "/dev/ear1"),
		LEDsDir:      get("NABAZTAG_LEDS_DIR", "/sys/class/leds"),
		ButtonPin:    get("NABAZTAG_BUTTON_PIN", "GPIO17"),
	}
}

type Hardware struct {
	Ears   Ears
	LEDs   LEDs
	Button Button
}

func New(ctx context.Context, cfg Config) (*Hardware, error) {
	h := &Hardware{}
	if cfg.Simulate {
		h.Ears = NewSimulatedEars()
		h.LEDs = NewSimulatedLEDs()
		return h, nil
	}
	ears, err := NewFileEars(cfg.EarLeftPath, cfg.EarRightPath)
	if err != nil {
		return nil, err
	}
	ears.WatchManual(ctx, 100*time.Millisecond)
	h.Ears = ears
	leds, err := NewSysfsLEDs(cfg.LEDsDir)
	if err != nil {
		ears.Close()
		return nil, err
	}
	h.LEDs = leds
	if cfg.ButtonPin != "" {
		btn, err := NewGPIOButton(cfg.ButtonPin)
		if err != nil {
			leds.Close()
			ears.Close()
			return nil, err
		}
		btn.Watch(ctx)
		h.Button = btn
	}
	return h, nil
}

func (h *Hardware) Close() error {
	if h.LEDs != nil {
		_ = h.LEDs.Close()
	}
	if h.Ears != nil {
		_ = h.Ears.Close()
	}
	if h.Button != nil {
		_ = h.Button.Close()
	}
	return nil
}
