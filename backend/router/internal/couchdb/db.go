package couchdb

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	kivik "github.com/go-kivik/kivik/v4"
	_ "github.com/go-kivik/kivik/v4/couchdb" // The CouchDB driver
	"github.com/joho/godotenv"

	"router/internal/consts"
)

var ErrNotFound = errors.New("not found")

// Store is the router's view of CouchDB. Create one at startup and share it.
type Store struct {
	Client   *kivik.Client
	Sessions *kivik.DB
	Config   *kivik.DB
	Matches  *kivik.DB

	backendPort string

	// config/servers changes rarely, so it is cached for a short while.
	mu        sync.RWMutex
	servers   ServersConfig
	serversAt time.Time

	logicNext atomic.Uint64 // round-robin counter for logikk servers letting us equlize the load
	// We need to use an atomic variable so its safe for multiple go ruttines. This way we dont need to mutex lock it.
}

const serversCacheTTL = 30 * time.Second

// Connect reads COUCHDB_* from the environment (or a .env file if present),
// connects, and verifies the database answers.
func Connect(ctx context.Context) (*Store, error) {
	_ = godotenv.Load()

	host := os.Getenv(consts.CouchURLEnv)
	user := os.Getenv(consts.CouchUserEnv)
	pass := os.Getenv(consts.CouchPasswordEnv)
	if host == "" || user == "" || pass == "" {
		return nil, fmt.Errorf("missing %s, %s or %s", consts.CouchURLEnv, consts.CouchUserEnv, consts.CouchPasswordEnv)
	}

	client, err := kivik.New("couch", fmt.Sprintf("http://%s:%s@%s:5984/", user, pass, host))
	if err != nil {
		return nil, fmt.Errorf("couchdb client: %w", err)
	}
	if _, err := client.Ping(ctx); err != nil {
		return nil, fmt.Errorf("couchdb unreachable at %s: %w", host, err)
	}

	port := os.Getenv(consts.BackendPortEnv)
	if port == "" {
		port = consts.DefaultBackendPort
	}

	return &Store{
		Client:      client,
		Sessions:    client.DB(consts.SessionsDB),
		Config:      client.DB(consts.ConfigDB),
		Matches:     client.DB(consts.MatchesDB),
		backendPort: port,
	}, nil
}

// notFound turns kivik's 404 into ErrNotFound so handlers can tell
// "no such document" apart from "database is down".
func notFound(err error) error {
	if err != nil && kivik.HTTPStatus(err) == http.StatusNotFound {
		return ErrNotFound
	}
	return err
}

func (s *Store) GetSession(ctx context.Context, id string) (Session, error) {
	var sess Session
	err := s.Sessions.Get(ctx, id).ScanDoc(&sess)
	return sess, notFound(err)
}

func (s *Store) DeleteSession(ctx context.Context, id, rev string) error {
	_, err := s.Sessions.Delete(ctx, id, rev)
	return notFound(err)
}

// Get all current servers
func (s *Store) Servers(ctx context.Context) (ServersConfig, error) {
	s.mu.RLock()
	fresh := time.Since(s.serversAt) < serversCacheTTL
	cfg := s.servers
	s.mu.RUnlock()
	if fresh {
		return cfg, nil
	}

	var loaded ServersConfig
	if err := s.Config.Get(ctx, consts.ServersDoc).ScanDoc(&loaded); err != nil {
		return ServersConfig{}, fmt.Errorf("read config/%s: %w", consts.ServersDoc, notFound(err))
	}

	s.mu.Lock()
	s.servers = loaded
	s.serversAt = time.Now()
	s.mu.Unlock()
	return loaded, nil
}

// LogicServer returns the business logic server address with port.
func (s *Store) LogicServer(ctx context.Context) (string, error) {
	cfg, err := s.Servers(ctx)
	if err != nil {
		return "", err
	}
	n := len(cfg.Logikk)
	if n == 0 {
		return "", fmt.Errorf("config/servers has no logikk entry")
	}

	i := s.logicNext.Add(1) - 1 // returns the new value, so subtract to start at 0
	// Since the counter will just keep increasing, we need modulo to keep it in the wanted range, If the counter ever
	// is filled then it will just wrapp around again.
	return s.withPort(cfg.Logikk[i%uint64(n)]), nil
}

// byType returns the addresses whose type matches game. The comparison is
// case insensitive so "tictactoe" from the frontend matches "TicTacToe" as written in the db.
func (s *Store) byType(name string, addrs, types []string, game string) []string {
	if len(addrs) != len(types) {
		log.Printf("config/servers: %s has %d entries but %stype has %d", name, len(addrs), name, len(types))
	}
	var out []string
	for i, typ := range types {
		if i < len(addrs) && strings.EqualFold(typ, game) {
			out = append(out, s.withPort(addrs[i]))
		}
	}
	return out
}

// MatchmakerFor finds the matchmaker for a game (one per game).
func (s *Store) MatchmakerFor(ctx context.Context, game string) (string, error) {
	cfg, err := s.Servers(ctx)
	if err != nil {
		return "", err
	}
	found := s.byType("matchmaker", cfg.Matchmaker, cfg.MatchmakerType, game)
	if len(found) == 0 {
		return "", ErrNotFound
	}
	if len(found) > 1 {
		log.Printf("config/servers: %d matchmakers for %s, using the first", len(found), game)
	}
	return found[0], nil
}

// SpillserversFor lists the game servers that run a game. The matchmaker
// chooses among these when it creates a match.
func (s *Store) SpillserversFor(ctx context.Context, game string) ([]string, error) {
	cfg, err := s.Servers(ctx)
	if err != nil {
		return nil, err
	}
	return s.byType("spillserver", cfg.Spillserver, cfg.SpillserverType, game), nil
}

func (s *Store) GetMatch(ctx context.Context, id string) (Match, error) {
	var m Match
	err := s.Matches.Get(ctx, id).ScanDoc(&m)
	return m, notFound(err)
}

// GameServerFor returns the spillserver that owns a match, read from the
// "matchlogg" document the matchmaker wrote. No document, no server field, or
// a finished match all give ErrNotFound.
func (s *Store) GameServerFor(ctx context.Context, matchID string) (string, error) {
	m, err := s.GetMatch(ctx, matchID)
	if err != nil {
		return "", err
	}
	if m.Server == "" || m.Status == "finished" {
		return "", ErrNotFound
	}
	return s.withPort(m.Server), nil
}

// withPort adds the backend port unless the address already has one.
func (s *Store) withPort(addr string) string {
	if strings.Contains(addr, ":") {
		return addr
	}
	return addr + ":" + s.backendPort
}
