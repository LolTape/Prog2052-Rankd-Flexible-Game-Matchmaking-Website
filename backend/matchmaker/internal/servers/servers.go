// Package servers picks the game server for a new match from config/servers.
package servers

import (
	"context"
	"errors"
	"log"
	"net"
	"strings"
	"sync"
	"time"
)

const (
	RefreshEvery = 30 * time.Second // how often config/servers is read again
	SkipFor      = 2 * time.Minute  // how long a server that did not answer is left out
	DefaultPort  = "8080"           // for addresses without a port, same as the router
)

var ErrNoList = errors.New("the list of game servers has not been loaded")

// Spillserver[i] runs the game in SpillserverType[i].
type Config struct {
	Spillserver     []string `json:"spillserver"`
	SpillserverType []string `json:"spillservertype"`
}

type Loader func(ctx context.Context) (Config, error)

type Picker struct {
	load Loader
	now  func() time.Time // replaced in tests

	mu        sync.Mutex
	cfg       Config
	loaded    bool
	checkedAt time.Time // last read attempt, successful or not
	turn      map[string]int
	skipUntil map[string]time.Time
}

func NewPicker(load Loader) *Picker {
	return &Picker{
		load:      load,
		now:       time.Now,
		turn:      make(map[string]int),
		skipUntil: make(map[string]time.Time),
	}
}

// Candidates returns the game servers to try, in order (round robin).
// Servers that failed recently are left out, unless that leaves none.
func (p *Picker) Candidates(ctx context.Context, game string) ([]string, error) {
	p.refresh(ctx)

	p.mu.Lock()
	defer p.mu.Unlock()

	if !p.loaded {
		return nil, ErrNoList
	}

	all := forGame(p.cfg, game)
	if len(all) == 0 {
		return nil, nil
	}

	now := p.now()
	usable := make([]string, 0, len(all))
	for _, addr := range all {
		if !p.skipUntil[addr].After(now) {
			usable = append(usable, addr)
		}
	}
	if len(usable) == 0 {
		usable = all
	}

	start := p.turn[game] % len(usable)
	p.turn[game]++

	ordered := make([]string, 0, len(usable))
	ordered = append(ordered, usable[start:]...)
	ordered = append(ordered, usable[:start]...)
	return ordered, nil
}

// MarkFailed leaves a game server out for SkipFor.
func (p *Picker) MarkFailed(addr string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.skipUntil[addr] = p.now().Add(SkipFor)
}

func (p *Picker) MarkOK(addr string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.skipUntil, addr)
}

// refresh reads config/servers again when the copy is old. If the read
// fails, the old copy is kept.
func (p *Picker) refresh(ctx context.Context) {
	p.mu.Lock()
	now := p.now()
	fresh := !p.checkedAt.IsZero() && now.Sub(p.checkedAt) < RefreshEvery
	if fresh && p.loaded {
		p.mu.Unlock()
		return
	}
	p.mu.Unlock()

	cfg, err := p.load(ctx)

	p.mu.Lock()
	defer p.mu.Unlock()
	p.checkedAt = p.now()

	if err != nil {
		if p.loaded {
			log.Printf("Could not read config/servers, keeping the old list of game servers: %v", err)
		} else {
			log.Printf("Could not read config/servers: %v", err)
		}
		return
	}

	if len(cfg.Spillserver) != len(cfg.SpillserverType) {
		log.Printf(
			"config/servers: spillserver has %d entries but spillservertype has %d",
			len(cfg.Spillserver), len(cfg.SpillserverType),
		)
	}

	p.cfg = cfg
	p.loaded = true

	// Forget servers that are no longer in the list
	listed := make(map[string]bool, len(cfg.Spillserver))
	for _, addr := range cfg.Spillserver {
		listed[WithPort(strings.TrimSpace(addr))] = true
	}
	for addr := range p.skipUntil {
		if !listed[addr] {
			delete(p.skipUntil, addr)
		}
	}
}

// The game name is compared without case, like in the router.
func forGame(cfg Config, game string) []string {
	var out []string
	for i, typ := range cfg.SpillserverType {
		if i >= len(cfg.Spillserver) {
			break
		}
		addr := strings.TrimSpace(cfg.Spillserver[i])
		if addr == "" || !strings.EqualFold(strings.TrimSpace(typ), game) {
			continue
		}
		out = append(out, WithPort(addr))
	}
	return out
}

func WithPort(addr string) string {
	if _, _, err := net.SplitHostPort(addr); err == nil {
		return addr
	}
	return net.JoinHostPort(addr, DefaultPort)
}
