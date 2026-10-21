package couchdb

import (
	"context"
	"testing"
	"time"
)

// Needs a reachable CouchDB and COUCHDB_* in the environment or ../../.env.
func TestConnectAndReadServers(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	store, err := Connect(ctx)
	if err != nil {
		t.Skipf("no CouchDB available: %v", err)
	}

	cfg, err := store.Servers(ctx)
	if err != nil {
		t.Fatalf("read config/servers: %v", err)
	}
	if len(cfg.Logikk) == 0 {
		t.Fatalf("config/servers has no logikk entry")
	}
	t.Logf("logikk=%v matchmaker=%v types=%v spillserver=%v",
		cfg.Logikk, cfg.Matchmaker, cfg.MatchmakerType, cfg.Spillserver)

	addr, err := store.MatchmakerFor(ctx, "tictactoe")
	if err != nil {
		t.Fatalf("MatchmakerFor(tictactoe): %v", err)
	}
	t.Logf("tictactoe matchmaker: %s", addr)
}
