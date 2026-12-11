package hardware

import (
	"context"
	"fmt"
	"sync"
	"time"

	"periph.io/x/conn/v3/gpio"
	"periph.io/x/conn/v3/gpio/gpioreg"
	"periph.io/x/host/v3"
)

type ButtonEvent struct {
	Pressed bool
	At      time.Time
}

type Button interface {
	Events() <-chan ButtonEvent
	Close() error
}

type GPIOButton struct {
	pin    gpio.PinIO
	events chan ButtonEvent
	done   chan struct{}
	once   sync.Once
}

func NewGPIOButton(pinName string) (*GPIOButton, error) {
	if _, err := host.Init(); err != nil {
		return nil, fmt.Errorf("periph host init: %w", err)
	}
	p := gpioreg.ByName(pinName)
	if p == nil {
		return nil, fmt.Errorf("gpio pin %q not found", pinName)
	}
	if err := p.In(gpio.PullUp, gpio.BothEdges); err != nil {
		return nil, fmt.Errorf("configure %s: %w", pinName, err)
	}
	b := &GPIOButton{
		pin:    p,
		events: make(chan ButtonEvent, 8),
		done:   make(chan struct{}),
	}
	return b, nil
}

func (b *GPIOButton) Watch(ctx context.Context) {
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-b.done:
				return
			default:
			}
			edge := b.pin.WaitForEdge(200 * time.Millisecond)
			if !edge {
				if ctx.Err() != nil {
					return
				}
				select {
				case <-ctx.Done():
					return
				case <-b.done:
					return
				default:
					continue
				}
			}
			pressed := b.pin.Read() == gpio.Low
			select {
			case b.events <- ButtonEvent{Pressed: pressed, At: time.Now()}:
			case <-ctx.Done():
				return
			case <-b.done:
				return
			}
		}
	}()
}

func (b *GPIOButton) Events() <-chan ButtonEvent { return b.events }

func (b *GPIOButton) Close() error {
	b.once.Do(func() { close(b.done) })
	return nil
}
