package audio

import (
	"context"
	"fmt"
	"io"
	"os/exec"
	"sync"
)

const chunkSize = 4096

type Capture struct {
	chunks chan []byte
	done   chan struct{}
	once   sync.Once
	cmd    *exec.Cmd
}

func StartCapture(ctx context.Context, rate int) (*Capture, error) {
	cmd := exec.CommandContext(ctx, "arecord",
		"-q", "-D", "hw:0,0", "-f", "S16_LE",
		"-r", fmt.Sprintf("%d", rate), "-c", "1", "-t", "raw", "-")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("arecord stdout: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("arecord start: %w (alsa-utils manquant ?)", err)
	}
	c := &Capture{
		chunks: make(chan []byte, 32),
		done:   make(chan struct{}),
		cmd:    cmd,
	}
	go func() {
		defer close(c.chunks)
		buf := make([]byte, chunkSize)
		for {
			n, err := stdout.Read(buf)
			if n > 0 {
				chunk := make([]byte, n)
				copy(chunk, buf[:n])
				select {
				case c.chunks <- chunk:
				case <-ctx.Done():
					return
				case <-c.done:
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()
	return c, nil
}

func (c *Capture) Chunks() <-chan []byte { return c.chunks }

func (c *Capture) Stop() {
	c.once.Do(func() {
		close(c.done)
		if c.cmd.Process != nil {
			_ = c.cmd.Process.Kill()
		}
		_ = c.cmd.Wait()
	})
}

type Player struct {
	simulate bool
	rate     int

	mu    sync.Mutex
	cmd   *exec.Cmd
	stdin io.WriteCloser
}

func NewPlayer(simulate bool, rate int) *Player {
	return &Player{simulate: simulate, rate: rate}
}

func (p *Player) startLocked() error {
	if p.simulate {
		return nil
	}
	cmd := exec.Command("aplay", "-q", "-D", "hw:0,0", "-f", "S16_LE",
		"-r", fmt.Sprintf("%d", p.rate), "-c", "1", "-t", "raw", "-")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("aplay stdin: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("aplay start: %w", err)
	}
	p.cmd = cmd
	p.stdin = stdin
	return nil
}

func (p *Player) Play(chunk []byte) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.simulate {
		return nil
	}
	if p.cmd == nil {
		if err := p.startLocked(); err != nil {
			return err
		}
	}
	if _, err := p.stdin.Write(chunk); err != nil {
		p.resetLocked()
		return fmt.Errorf("aplay write: %w", err)
	}
	return nil
}

func (p *Player) resetLocked() {
	if p.cmd != nil && p.cmd.Process != nil {
		_ = p.cmd.Process.Kill()
		_ = p.cmd.Wait()
	}
	p.cmd = nil
	p.stdin = nil
}

func (p *Player) Interrupt() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.resetLocked()
}

func (p *Player) Close() { p.Interrupt() }
