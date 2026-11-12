package couchdb

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	kivik "github.com/go-kivik/kivik/v4"

	"router/internal/consts"
	"router/internal/couchtest"
)

// These tests run against an in-memory fake CouchDB (internal/couchtest), so
// they need no database and no environment variables.

func newTestStore(t *testing.T) (*Store, *couchtest.Fake) {
	t.Helper()
	fake := couchtest.New(t)
	client, err := kivik.New("couch", fake.URL())
	if err != nil {
		t.Fatalf("kivik.New: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return &Store{
		Client:      client,
		Sessions:    client.DB(consts.SessionsDB),
		Config:      client.DB(consts.ConfigDB),
		Matches:     client.DB(consts.MatchesDB),
		backendPort: "8080",
	}, fake
}

func putServers(fake *couchtest.Fake, doc map[string]any) {
	fake.Put(consts.ConfigDB, consts.ServersDoc, doc)
}

// ---- Connect ----

func TestConnectRequiresAllSettings(t *testing.T) {
	cases := map[string][3]string{
		"nothing set":      {"", "", ""},
		"missing host":     {"", "admin", "secret"},
		"missing user":     {"10.0.0.20", "", "secret"},
		"missing password": {"10.0.0.20", "admin", ""},
	}
	for name, env := range cases {
		t.Run(name, func(t *testing.T) {
			t.Setenv(consts.CouchURLEnv, env[0])
			t.Setenv(consts.CouchUserEnv, env[1])
			t.Setenv(consts.CouchPasswordEnv, env[2])

			store, err := Connect(context.Background())
			if err == nil {
				t.Fatalf("Connect succeeded with incomplete settings: %+v", store)
			}
			if store != nil {
				t.Errorf("store = %+v, want nil on error", store)
			}
		})
	}
}

// ---- withPort ----

func TestWithPort(t *testing.T) {
	s := &Store{backendPort: "9000"}
	cases := []struct{ in, want string }{
		{"10.0.0.5", "10.0.0.5:9000"},
		{"10.0.0.5:8080", "10.0.0.5:8080"},
		{"logikk.internal", "logikk.internal:9000"},
		{"logikk.internal:1234", "logikk.internal:1234"},
	}
	for _, c := range cases {
		if got := s.withPort(c.in); got != c.want {
			t.Errorf("withPort(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// ---- notFound ----

func TestNotFound(t *testing.T) {
	if err := notFound(nil); err != nil {
		t.Errorf("notFound(nil) = %v, want nil", err)
	}

	other := errors.New("boom")
	if err := notFound(other); err != other {
		t.Errorf("notFound(other) = %v, want the same error back", err)
	}
}

// ---- sessions ----

func TestGetSession(t *testing.T) {
	store, fake := newTestStore(t)
	expiry := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	fake.Put(consts.SessionsDB, "tok-1", map[string]any{
		"username": "ola",
		"expiryAt": expiry.Format(time.RFC3339),
	})

	sess, err := store.GetSession(context.Background(), "tok-1")
	if err != nil {
		t.Fatalf("GetSession: %v", err)
	}
	if sess.SessionId != "tok-1" {
		t.Errorf("SessionId = %q, want tok-1", sess.SessionId)
	}
	if sess.Rev != couchtest.Rev {
		t.Errorf("Rev = %q, want %q", sess.Rev, couchtest.Rev)
	}
	if sess.Username != "ola" {
		t.Errorf("Username = %q, want ola", sess.Username)
	}
	if !sess.ExpiryAt.Equal(expiry) {
		t.Errorf("ExpiryAt = %v, want %v", sess.ExpiryAt, expiry)
	}
}

func TestGetSessionMissingIsErrNotFound(t *testing.T) {
	store, _ := newTestStore(t)

	_, err := store.GetSession(context.Background(), "nope")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestGetSessionDatabaseErrorIsNotErrNotFound(t *testing.T) {
	store, fake := newTestStore(t)
	fake.Put(consts.SessionsDB, "tok-1", map[string]any{"username": "ola"})
	fake.SetDown(true)

	_, err := store.GetSession(context.Background(), "tok-1")
	if err == nil {
		t.Fatal("expected an error while the database is down")
	}
	if errors.Is(err, ErrNotFound) {
		t.Fatalf("a broken database must not look like a missing document: %v", err)
	}
}

func TestDeleteSession(t *testing.T) {
	store, fake := newTestStore(t)
	fake.Put(consts.SessionsDB, "tok-1", map[string]any{"username": "ola"})

	if err := store.DeleteSession(context.Background(), "tok-1", couchtest.Rev); err != nil {
		t.Fatalf("DeleteSession: %v", err)
	}
	if fake.Has(consts.SessionsDB, "tok-1") {
		t.Error("session still exists after DeleteSession")
	}
}

func TestDeleteSessionWrongRevKeepsDocument(t *testing.T) {
	store, fake := newTestStore(t)
	fake.Put(consts.SessionsDB, "tok-1", map[string]any{"username": "ola"})

	err := store.DeleteSession(context.Background(), "tok-1", "9-stale")
	if err == nil {
		t.Fatal("expected a conflict error for a stale revision")
	}
	if errors.Is(err, ErrNotFound) {
		t.Errorf("a conflict must not be reported as ErrNotFound: %v", err)
	}
	if !fake.Has(consts.SessionsDB, "tok-1") {
		t.Error("session was deleted despite the stale revision")
	}
}

func TestDeleteSessionMissingIsErrNotFound(t *testing.T) {
	store, _ := newTestStore(t)

	err := store.DeleteSession(context.Background(), "nope", couchtest.Rev)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

// ---- config/servers ----

func TestServersReadsDocument(t *testing.T) {
	store, fake := newTestStore(t)
	putServers(fake, map[string]any{
		"routers":         []string{"10.0.0.1"},
		"matchmaker":      []string{"10.0.0.2"},
		"matchmakertype":  []string{"TicTacToe"},
		"spillserver":     []string{"10.0.0.3", "10.0.0.4"},
		"spillservertype": []string{"TicTacToe", "Chess"},
		"logikk":          []string{"10.0.0.5", "10.0.0.6"},
	})

	got, err := store.Servers(context.Background())
	if err != nil {
		t.Fatalf("Servers: %v", err)
	}
	want := ServersConfig{
		Routers:         []string{"10.0.0.1"},
		Matchmaker:      []string{"10.0.0.2"},
		MatchmakerType:  []string{"TicTacToe"},
		Spillserver:     []string{"10.0.0.3", "10.0.0.4"},
		SpillserverType: []string{"TicTacToe", "Chess"},
		Logikk:          []string{"10.0.0.5", "10.0.0.6"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Servers = %+v\nwant      %+v", got, want)
	}
}

func TestServersIsCached(t *testing.T) {
	store, fake := newTestStore(t)
	putServers(fake, map[string]any{"logikk": []string{"10.0.0.5"}})
	ctx := context.Background()

	if _, err := store.Servers(ctx); err != nil {
		t.Fatalf("first Servers: %v", err)
	}

	// A change in the database is not seen while the cached copy is fresh.
	putServers(fake, map[string]any{"logikk": []string{"10.0.0.99"}})
	got, err := store.Servers(ctx)
	if err != nil {
		t.Fatalf("second Servers: %v", err)
	}
	if !reflect.DeepEqual(got.Logikk, []string{"10.0.0.5"}) {
		t.Errorf("Logikk = %v, want the cached [10.0.0.5]", got.Logikk)
	}
	if n := fake.Hits("GET", consts.ConfigDB, consts.ServersDoc); n != 1 {
		t.Errorf("config/servers was read %d times, want 1", n)
	}
}

func TestServersReloadsWhenCacheExpires(t *testing.T) {
	store, fake := newTestStore(t)
	putServers(fake, map[string]any{"logikk": []string{"10.0.0.5"}})
	ctx := context.Background()

	if _, err := store.Servers(ctx); err != nil {
		t.Fatalf("first Servers: %v", err)
	}

	putServers(fake, map[string]any{"logikk": []string{"10.0.0.99"}})
	store.mu.Lock()
	store.serversAt = time.Now().Add(-serversCacheTTL - time.Second) // age the cache
	store.mu.Unlock()

	got, err := store.Servers(ctx)
	if err != nil {
		t.Fatalf("second Servers: %v", err)
	}
	if !reflect.DeepEqual(got.Logikk, []string{"10.0.0.99"}) {
		t.Errorf("Logikk = %v, want the reloaded [10.0.0.99]", got.Logikk)
	}
	if n := fake.Hits("GET", consts.ConfigDB, consts.ServersDoc); n != 2 {
		t.Errorf("config/servers was read %d times, want 2", n)
	}
}

func TestServersMissingDocument(t *testing.T) {
	store, _ := newTestStore(t)

	cfg, err := store.Servers(context.Background())
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want it to wrap ErrNotFound", err)
	}
	if !reflect.DeepEqual(cfg, ServersConfig{}) {
		t.Errorf("cfg = %+v, want empty on error", cfg)
	}
}

func TestServersFailureIsNotCached(t *testing.T) {
	store, fake := newTestStore(t)
	putServers(fake, map[string]any{"logikk": []string{"10.0.0.5"}})
	ctx := context.Background()

	fake.SetDown(true)
	if _, err := store.Servers(ctx); err == nil {
		t.Fatal("expected an error while the database is down")
	}

	// As soon as the database is back the next call must succeed.
	fake.SetDown(false)
	got, err := store.Servers(ctx)
	if err != nil {
		t.Fatalf("Servers after recovery: %v", err)
	}
	if !reflect.DeepEqual(got.Logikk, []string{"10.0.0.5"}) {
		t.Errorf("Logikk = %v, want [10.0.0.5]", got.Logikk)
	}
}

// ---- LogicServer ----

func TestLogicServerRoundRobin(t *testing.T) {
	store, fake := newTestStore(t)
	putServers(fake, map[string]any{"logikk": []string{"10.0.0.5", "10.0.0.6:9090", "10.0.0.7"}})

	want := []string{
		"10.0.0.5:8080", "10.0.0.6:9090", "10.0.0.7:8080", // first lap
		"10.0.0.5:8080", "10.0.0.6:9090", "10.0.0.7:8080", // wraps around
	}
	for i, w := range want {
		got, err := store.LogicServer(context.Background())
		if err != nil {
			t.Fatalf("call %d: %v", i, err)
		}
		if got != w {
			t.Errorf("call %d = %q, want %q", i, got, w)
		}
	}
}

func TestLogicServerNoEntries(t *testing.T) {
	store, fake := newTestStore(t)
	putServers(fake, map[string]any{"logikk": []string{}})

	addr, err := store.LogicServer(context.Background())
	if err == nil {
		t.Fatalf("LogicServer = %q, want an error when there are no logikk servers", addr)
	}
}

func TestLogicServerPropagatesConfigError(t *testing.T) {
	store, fake := newTestStore(t)
	fake.SetDown(true)

	if _, err := store.LogicServer(context.Background()); err == nil {
		t.Fatal("expected an error while the database is down")
	}
}

// Run with -race: many goroutines share the counter and the config cache.
func TestLogicServerConcurrentCallsSpreadEvenly(t *testing.T) {
	store, fake := newTestStore(t)
	putServers(fake, map[string]any{"logikk": []string{"a:1", "b:1", "c:1", "d:1"}})
	if _, err := store.Servers(context.Background()); err != nil { // warm the cache
		t.Fatalf("Servers: %v", err)
	}

	const workers, perWorker = 20, 100
	var (
		wg     sync.WaitGroup
		mu     sync.Mutex
		counts = map[string]int{}
	)
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < perWorker; i++ {
				addr, err := store.LogicServer(context.Background())
				if err != nil {
					t.Errorf("LogicServer: %v", err)
					return
				}
				mu.Lock()
				counts[addr]++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()

	for _, addr := range []string{"a:1", "b:1", "c:1", "d:1"} {
		if counts[addr] != workers*perWorker/4 {
			t.Errorf("%s got %d requests, want %d (counts: %v)", addr, counts[addr], workers*perWorker/4, counts)
		}
	}
}

// ---- byType ----

func TestByType(t *testing.T) {
	s := &Store{backendPort: "8080"}
	cases := []struct {
		name         string
		addrs, types []string
		game         string
		want         []string
	}{
		{"exact match", []string{"10.0.0.2"}, []string{"TicTacToe"}, "TicTacToe", []string{"10.0.0.2:8080"}},
		{"case insensitive", []string{"10.0.0.2"}, []string{"TicTacToe"}, "tictactoe", []string{"10.0.0.2:8080"}},
		{"several matches keep order", []string{"a", "b", "c:1"}, []string{"chess", "go", "Chess"}, "chess", []string{"a:8080", "c:1"}},
		{"no match", []string{"a"}, []string{"chess"}, "go", nil},
		{"empty config", nil, nil, "chess", nil},
		{"more types than addresses", []string{"a"}, []string{"go", "chess"}, "chess", nil},
		{"more addresses than types", []string{"a", "b"}, []string{"chess"}, "chess", []string{"a:8080"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := s.byType("matchmaker", c.addrs, c.types, c.game)
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("byType = %v, want %v", got, c.want)
			}
		})
	}
}

// ---- MatchmakerFor / SpillserversFor ----

func TestMatchmakerFor(t *testing.T) {
	store, fake := newTestStore(t)
	putServers(fake, map[string]any{
		"matchmaker":     []string{"10.0.0.2", "10.0.0.3:7000", "10.0.0.4"},
		"matchmakertype": []string{"TicTacToe", "Chess", "chess"},
	})
	ctx := context.Background()

	got, err := store.MatchmakerFor(ctx, "tictactoe")
	if err != nil {
		t.Fatalf("MatchmakerFor(tictactoe): %v", err)
	}
	if got != "10.0.0.2:8080" {
		t.Errorf("MatchmakerFor(tictactoe) = %q, want 10.0.0.2:8080", got)
	}

	// Two matchmakers claim chess: the first one wins.
	got, err = store.MatchmakerFor(ctx, "CHESS")
	if err != nil {
		t.Fatalf("MatchmakerFor(CHESS): %v", err)
	}
	if got != "10.0.0.3:7000" {
		t.Errorf("MatchmakerFor(CHESS) = %q, want 10.0.0.3:7000", got)
	}
}

func TestMatchmakerForUnknownGame(t *testing.T) {
	store, fake := newTestStore(t)
	putServers(fake, map[string]any{
		"matchmaker":     []string{"10.0.0.2"},
		"matchmakertype": []string{"TicTacToe"},
	})

	_, err := store.MatchmakerFor(context.Background(), "ludo")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestMatchmakerForDatabaseError(t *testing.T) {
	store, fake := newTestStore(t)
	fake.SetDown(true)

	_, err := store.MatchmakerFor(context.Background(), "tictactoe")
	if err == nil {
		t.Fatal("expected an error while the database is down")
	}
	if errors.Is(err, ErrNotFound) {
		t.Fatalf("a broken database must not look like an unknown game: %v", err)
	}
}

func TestSpillserversFor(t *testing.T) {
	store, fake := newTestStore(t)
	putServers(fake, map[string]any{
		"spillserver":     []string{"10.0.0.3", "10.0.0.4", "10.0.0.5:9000"},
		"spillservertype": []string{"TicTacToe", "Chess", "tictactoe"},
	})
	ctx := context.Background()

	got, err := store.SpillserversFor(ctx, "tictactoe")
	if err != nil {
		t.Fatalf("SpillserversFor: %v", err)
	}
	if want := []string{"10.0.0.3:8080", "10.0.0.5:9000"}; !reflect.DeepEqual(got, want) {
		t.Errorf("SpillserversFor(tictactoe) = %v, want %v", got, want)
	}

	// An unknown game is an empty list, not an error.
	got, err = store.SpillserversFor(ctx, "ludo")
	if err != nil {
		t.Fatalf("SpillserversFor(ludo): %v", err)
	}
	if len(got) != 0 {
		t.Errorf("SpillserversFor(ludo) = %v, want none", got)
	}
}

func TestSpillserversForDatabaseError(t *testing.T) {
	store, fake := newTestStore(t)
	fake.SetDown(true)

	if _, err := store.SpillserversFor(context.Background(), "tictactoe"); err == nil {
		t.Fatal("expected an error while the database is down")
	}
}

// ---- matches ----

func TestGetMatch(t *testing.T) {
	store, fake := newTestStore(t)
	fake.Put(consts.MatchesDB, "m1", map[string]any{
		"game":    "tictactoe",
		"players": []string{"ola", "kari"},
		"server":  "10.0.0.3",
		"status":  "active",
	})

	got, err := store.GetMatch(context.Background(), "m1")
	if err != nil {
		t.Fatalf("GetMatch: %v", err)
	}
	want := Match{
		ID:      "m1",
		Rev:     couchtest.Rev,
		Game:    "tictactoe",
		Players: []string{"ola", "kari"},
		Server:  "10.0.0.3",
		Status:  "active",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("GetMatch = %+v\nwant       %+v", got, want)
	}
}

func TestGetMatchMissingIsErrNotFound(t *testing.T) {
	store, _ := newTestStore(t)

	_, err := store.GetMatch(context.Background(), "nope")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestGameServerFor(t *testing.T) {
	cases := []struct {
		name    string
		doc     map[string]any // nil: no document at all
		want    string
		missing bool
	}{
		{"active match gets the backend port", map[string]any{"server": "10.0.0.3", "status": "active"}, "10.0.0.3:8080", false},
		{"created match with its own port", map[string]any{"server": "10.0.0.3:9000", "status": "created"}, "10.0.0.3:9000", false},
		{"status is optional", map[string]any{"server": "10.0.0.3"}, "10.0.0.3:8080", false},
		{"finished match", map[string]any{"server": "10.0.0.3", "status": "finished"}, "", true},
		{"no server assigned", map[string]any{"status": "active"}, "", true},
		{"no document", nil, "", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			store, fake := newTestStore(t)
			if c.doc != nil {
				fake.Put(consts.MatchesDB, "m1", c.doc)
			}

			got, err := store.GameServerFor(context.Background(), "m1")
			if c.missing {
				if !errors.Is(err, ErrNotFound) {
					t.Fatalf("GameServerFor = %q, %v; want ErrNotFound", got, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("GameServerFor: %v", err)
			}
			if got != c.want {
				t.Errorf("GameServerFor = %q, want %q", got, c.want)
			}
		})
	}
}

func TestGameServerForDatabaseError(t *testing.T) {
	store, fake := newTestStore(t)
	fake.Put(consts.MatchesDB, "m1", map[string]any{"server": "10.0.0.3", "status": "active"})
	fake.SetDown(true)

	_, err := store.GameServerFor(context.Background(), "m1")
	if err == nil {
		t.Fatal("expected an error while the database is down")
	}
	if errors.Is(err, ErrNotFound) {
		t.Fatalf("a broken database must not look like a missing match: %v", err)
	}
}
