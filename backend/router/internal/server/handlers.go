package server

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"

	"router/internal/couchdb"
)

// lookupTimeout bounds the CouchDB lookup only. The proxied request gets the
// original context, so a WebSocket is never cut by this deadline.
const lookupTimeout = 3 * time.Second

// api forwards everything under /api/ to the business logic server. (THis is all http requests, no websocets.)
func (rt *Router) api(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), lookupTimeout)
	addr, err := rt.store.LogicServer(ctx)
	cancel()
	if err != nil {
		log.Printf("api: no logic server: %v", err)
		http.Error(w, "service unavailable", http.StatusServiceUnavailable)
		return
	}
	rt.proxy.To(w, r, addr)
}

// queue forwards the WebSocket to the matchmaker for the given game.
func (rt *Router) queue(w http.ResponseWriter, r *http.Request) {
	game := r.PathValue("game")

	ctx, cancel := context.WithTimeout(r.Context(), lookupTimeout)
	addr, err := rt.store.MatchmakerFor(ctx, game)
	cancel()
	if errors.Is(err, couchdb.ErrNotFound) {
		http.Error(w, "unknown game", http.StatusNotFound)
		return
	}
	if err != nil {
		log.Printf("queue %s: %v", game, err)
		http.Error(w, "service unavailable", http.StatusServiceUnavailable)
		return
	}

	log.Printf("queue %s -> %s", game, addr)
	rt.proxy.To(w, r, addr)
}

// play forwards the WebSocket to the spillserver that owns the match.
func (rt *Router) play(w http.ResponseWriter, r *http.Request) {
	matchID := r.PathValue("matchID")

	ctx, cancel := context.WithTimeout(r.Context(), lookupTimeout)
	addr, err := rt.store.GameServerFor(ctx, matchID)
	cancel()
	if errors.Is(err, couchdb.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		log.Printf("play %s: %v", matchID, err)
		http.Error(w, "service unavailable", http.StatusServiceUnavailable)
		return
	}

	log.Printf("play %s -> %s", matchID, addr)
	rt.proxy.To(w, r, addr)
}
