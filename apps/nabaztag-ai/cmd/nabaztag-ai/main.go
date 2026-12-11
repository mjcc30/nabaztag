package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/mjcc30/nabaztag/apps/nabaztag-ai/internal/ai"
	"github.com/mjcc30/nabaztag/apps/nabaztag-ai/internal/audio"
	"github.com/mjcc30/nabaztag/apps/nabaztag-ai/internal/hardware"
)

type state int

const (
	stateIdle state = iota
	stateListening
	stateThinking
	stateSpeaking
)

func (s state) String() string {
	switch s {
	case stateListening:
		return "listening"
	case stateThinking:
		return "thinking"
	case stateSpeaking:
		return "speaking"
	default:
		return "idle"
	}
}

type app struct {
	hw      *hardware.Hardware
	client  ai.Client
	player  *audio.Player
	rate    int
	sim     bool
	current state

	capMu sync.Mutex
	cap   *audio.Capture
}

func (a *app) storeCapture(c *audio.Capture) {
	a.capMu.Lock()
	defer a.capMu.Unlock()
	a.cap = c
}

func (a *app) loadCapture() *audio.Capture {
	a.capMu.Lock()
	defer a.capMu.Unlock()
	return a.cap
}

func main() {
	selftest := flag.Bool("selftest", false, "run hardware self-test and exit")
	flag.Parse()

	cfg := hardware.ConfigFromEnv()
	rate := 16000
	if v := os.Getenv("NABAZTAG_AUDIO_RATE"); v != "" {
		fmt.Sscanf(v, "%d", &rate)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	hw, err := hardware.New(ctx, cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "hardware init failed: %v\n", err)
		os.Exit(1)
	}
	defer hw.Close()

	if *selftest {
		runSelfTest(ctx, hw)
		return
	}

	aicfg := ai.ConfigFromEnv()
	client := ai.NewLocalWSClient(aicfg)
	if err := client.Connect(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "ai connect failed: %v\n", err)
		os.Exit(1)
	}
	defer client.Close()

	a := &app{
		hw:     hw,
		client: client,
		player: audio.NewPlayer(cfg.Simulate, rate),
		rate:   rate,
		sim:    cfg.Simulate,
	}

	go a.eventLoop(ctx)

	if cfg.Simulate {
		a.stdinLoop(ctx)
	} else {
		a.buttonLoop(ctx)
	}

	<-ctx.Done()
	fmt.Println("shutting down")
	hw.LEDs.Off()
}

func (a *app) setState(s state) {
	a.current = s
	led := map[state]hardware.LEDState{
		stateIdle:      hardware.StateIdle,
		stateListening: hardware.StateListen,
		stateThinking:  hardware.StateThink,
		stateSpeaking:  hardware.StateSpeak,
	}[s]
	a.hw.LEDs.SetState(context.Background(), led)
	fmt.Printf("state -> %s\n", s)
}

func (a *app) buttonLoop(ctx context.Context) {
	if a.hw.Button == nil {
		fmt.Println("no button, idling")
		<-ctx.Done()
		return
	}
	for {
		select {
		case <-ctx.Done():
			return
		case ev := <-a.hw.Button.Events():
			if ev.Pressed {
				a.startTalk(ctx)
			} else {
				a.stopTalk(ctx)
			}
		}
	}
}

func (a *app) stdinLoop(ctx context.Context) {
	fmt.Println("simulation: 's' = appuyer, 'e' = relacher, 'q' = quitter")
	sc := bufio.NewScanner(os.Stdin)
	for sc.Scan() {
		switch strings.TrimSpace(sc.Text()) {
		case "s":
			a.startTalk(ctx)
		case "e":
			a.stopTalk(ctx)
		case "q":
			return
		}
	}
}

func (a *app) startTalk(ctx context.Context) {
	if a.current == stateListening || a.current == stateSpeaking {
		a.player.Interrupt()
	}
	if a.current == stateListening {
		return
	}
	a.setState(stateListening)
	if a.sim {
		go func() {
			t := time.NewTicker(100 * time.Millisecond)
			defer t.Stop()
			chunk := make([]byte, 3200)
			for {
				select {
				case <-ctx.Done():
					return
				case <-t.C:
					if a.current != stateListening {
						return
					}
					if err := a.client.SendAudio(ctx, chunk); err != nil {
						fmt.Fprintf(os.Stderr, "send audio: %v\n", err)
						return
					}
				}
			}
		}()
		return
	}
	cap, err := audio.StartCapture(ctx, a.rate)
	if err != nil {
		fmt.Fprintf(os.Stderr, "capture: %v\n", err)
		a.setState(stateIdle)
		return
	}
	go func() {
		for chunk := range cap.Chunks() {
			if a.current != stateListening {
				break
			}
			if err := a.client.SendAudio(ctx, chunk); err != nil {
				fmt.Fprintf(os.Stderr, "send audio: %v\n", err)
				break
			}
		}
	}()
	a.storeCapture(cap)
}

func (a *app) stopTalk(ctx context.Context) {
	if a.current != stateListening {
		return
	}
	if c := a.loadCapture(); c != nil {
		c.Stop()
		a.storeCapture(nil)
	}
	a.setState(stateThinking)
	if err := a.client.Commit(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "commit: %v\n", err)
		a.setState(stateIdle)
	}
}

func (a *app) eventLoop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case ev := <-a.client.Events():
			switch ev.Type {
			case ai.EventAudio:
				if a.current != stateSpeaking {
					a.setState(stateSpeaking)
				}
				if err := a.player.Play(ev.Audio); err != nil {
					fmt.Fprintf(os.Stderr, "play: %v\n", err)
				}
			case ai.EventTool:
				a.handleTool(ctx, ev.Tool)
			case ai.EventText:
				fmt.Printf("ai: %s\n", ev.Text)
			case ai.EventDone:
				a.player.Interrupt()
				a.setState(stateIdle)
			case ai.EventError:
				fmt.Fprintf(os.Stderr, "ai error: %v\n", ev.Err)
				a.hw.LEDs.SetState(ctx, hardware.StateError)
				time.Sleep(2 * time.Second)
				a.setState(stateIdle)
			}
		}
	}
}

func (a *app) handleTool(ctx context.Context, t *ai.ToolCall) {
	var result any
	switch t.Name {
	case "move_ears":
		var args struct {
			Left  int `json:"left"`
			Right int `json:"right"`
		}
		if err := json.Unmarshal(t.Arguments, &args); err != nil {
			result = map[string]string{"error": err.Error()}
		} else if err := a.hw.Ears.Move(ctx, args.Left, args.Right); err != nil {
			result = map[string]string{"error": err.Error()}
		} else {
			result = map[string]string{"status": "ok"}
		}
	case "set_leds":
		var args struct {
			Color   string `json:"color"`
			Pattern string `json:"pattern"`
		}
		if err := json.Unmarshal(t.Arguments, &args); err != nil {
			result = map[string]string{"error": err.Error()}
		} else {
			r, g, b := colorRGB(args.Color)
			a.hw.LEDs.SetRGB(uint8(r), uint8(g), uint8(b))
			result = map[string]string{"status": "ok"}
		}
	default:
		result = map[string]string{"error": "unknown tool " + t.Name}
	}
	if err := a.client.SendToolResult(ctx, t.ID, result); err != nil {
		fmt.Fprintf(os.Stderr, "tool result: %v\n", err)
	}
}

func colorRGB(name string) (int, int, int) {
	switch strings.ToLower(name) {
	case "red", "rouge":
		return 255, 0, 0
	case "green", "vert":
		return 0, 255, 0
	case "blue", "bleu":
		return 0, 0, 255
	case "yellow", "jaune":
		return 255, 255, 0
	case "purple", "violet":
		return 128, 0, 128
	case "white", "blanc":
		return 255, 255, 255
	case "off":
		return 0, 0, 0
	default:
		return 0, 0, 40
	}
}

func runSelfTest(ctx context.Context, hw *hardware.Hardware) {
	fmt.Println("== ears ==")
	l, r, err := hw.Ears.Positions()
	fmt.Printf("positions: left=%d right=%d err=%v\n", l, r, err)
	for _, p := range []int{hardware.EarMax, hardware.EarMin, 8} {
		err := hw.Ears.Move(ctx, p, p)
		fmt.Printf("move to %d: err=%v\n", p, err)
		time.Sleep(600 * time.Millisecond)
	}

	fmt.Println("== leds ==")
	for _, s := range []hardware.LEDState{
		hardware.StateIdle, hardware.StateListen, hardware.StateThink,
		hardware.StateSpeak, hardware.StateError,
	} {
		fmt.Printf("state %s\n", s)
		hw.LEDs.SetState(ctx, s)
		time.Sleep(1200 * time.Millisecond)
	}
	hw.LEDs.Off()

	fmt.Println("== button (5s) ==")
	if hw.Button == nil {
		fmt.Println("no button configured")
		return
	}
	deadline := time.After(5 * time.Second)
loop:
	for {
		select {
		case ev := <-hw.Button.Events():
			fmt.Printf("button event: pressed=%v at=%s\n", ev.Pressed, ev.At.Format(time.RFC3339))
		case <-deadline:
			break loop
		case <-ctx.Done():
			break loop
		}
	}
	fmt.Println("self-test done")
}
