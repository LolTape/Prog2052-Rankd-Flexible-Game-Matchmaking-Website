// Package games keeps track of which games the matchmaker has a queue for.
package games

import (
	"context"
	"log"
	"sort"
	"strings"
	"sync"
)

// Lookup reports whether the game is in the games database.
type Lookup func(ctx context.Context, game string) (bool, error)

type Registry struct {
	lookup Lookup

	mu    sync.RWMutex
	known map[string]bool
}

func NewRegistry(lookup Lookup) *Registry {
	return &Registry{
		lookup: lookup,
		known:  make(map[string]bool),
	}
}

func (r *Registry) Add(games ...string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, game := range games {
		if ValidID(game) {
			r.known[game] = true
		}
	}
}

// Has reports whether players can queue for the game. An unknown game is
// looked up in the database, and remembered if it is there.
func (r *Registry) Has(ctx context.Context, game string) bool {
	if !ValidID(game) {
		return false
	}

	r.mu.RLock()
	known := r.known[game]
	r.mu.RUnlock()
	if known {
		return true
	}

	if r.lookup == nil {
		return false
	}

	exists, err := r.lookup(ctx, game)
	if err != nil {
		log.Printf("Could not look up the game %q: %v", game, err)
		return false
	}
	if !exists {
		return false
	}

	r.mu.Lock()
	r.known[game] = true
	r.mu.Unlock()

	log.Printf("New game found in the database, queue opened for: %s", game)
	return true
}

func (r *Registry) Known() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()

	games := make([]string, 0, len(r.known))
	for game := range r.known {
		games = append(games, game)
	}
	sort.Strings(games)
	return games
}

// Ids that start with "_" belong to CouchDB.
func ValidID(id string) bool {
	return id != "" && !strings.HasPrefix(id, "_") && !strings.ContainsAny(id, "/ ")
}
