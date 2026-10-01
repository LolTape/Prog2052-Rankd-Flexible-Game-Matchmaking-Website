package server

import (
	"log"
	"net/http"
)

func (rt *Router) play(w http.ResponseWriter, r *http.Request) {
	matchID := r.PathValue("matchID")

	addr := gameServerFor(matchID)
	if addr == "" {
		http.NotFound(w, r)
		return
	}

	// log.Printf("play %s -> %s", matchID, addr)
	rt.proxy.To(w, r, addr)
}

func (rt *Router) queue(w http.ResponseWriter, r *http.Request) {
	game := r.PathValue("game")

	addr := matchmakerFor(game)
	if addr == "" {
		http.Error(w, "unknown game", http.StatusNotFound)
		return
	}

	log.Printf("queue %s -> %s", game, addr)
	rt.proxy.To(w, r, addr)
}
