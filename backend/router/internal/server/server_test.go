package server

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	kivik "github.com/go-kivik/kivik/v4"
	_ "github.com/go-kivik/kivik/v4/couchdb"

	"router/internal/authentication"
	"router/internal/consts"
	"router/internal/couchdb"
	"router/internal/couchtest"
)

// These tests run the real handlers and proxy against an in-memory fake
// CouchDB (internal/couchtest) and local HTTP servers standing in for the
// logikk, matchmaker and spillserver backends.

// ---- helpers ----

func newTestRouter(t *testing.T) (*Router, *couchtest.Fake) {
	t.Helper()
	fake := couchtest.New(t)
	client, err := kivik.New("couch", fake.URL())
	if err != nil {
		t.Fatalf("kivik.New: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })
	store := &couchdb.Store{
		Client:   client,
		Sessions: client.DB(consts.SessionsDB),
		Config:   client.DB(consts.ConfigDB),
		Matches:  client.DB(consts.MatchesDB),
	}
	return &Router{proxy: NewProxy(), store: store, auth: authentication.New(store)}, fake
}

// routes wires the handlers to the same patterns MainFunction uses, with or
// without the authentication check in front.
func routes(rt *Router, withAuth bool) http.Handler {
	wrap := func(h http.HandlerFunc) http.HandlerFunc {
		if withAuth {
			return rt.auth.Check(h)
		}
		return h
	}
	mux := http.NewServeMux()
	mux.HandleFunc(consts.API_PATH, wrap(rt.api))
	mux.HandleFunc(consts.QUEUE_PATH, wrap(rt.queue))
	mux.HandleFunc(consts.PLAY_PATH, wrap(rt.play))
	return mux
}

// seen is what a backend recorded about one request it received.
type seen struct {
	Method string
	Path   string
	Query  string
	Host   string
	Body   string
	Header http.Header
}

// backend is a local HTTP server standing in for one of the services behind
// the router. It answers every request with its own name.
type backend struct {
	name string
	addr string // host:port, as it would be written in CouchDB

	mu   sync.Mutex
	reqs []seen
}

func newBackend(t *testing.T, name string) *backend {
	t.Helper()
	b := &backend{name: name}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		b.mu.Lock()
		b.reqs = append(b.reqs, seen{r.Method, r.URL.Path, r.URL.RawQuery, r.Host, string(body), r.Header.Clone()})
		b.mu.Unlock()

		w.Header().Set("X-Backend", name)
		w.WriteHeader(http.StatusAccepted)
		fmt.Fprint(w, "hello from "+name)
	}))
	t.Cleanup(srv.Close)
	b.addr = strings.TrimPrefix(srv.URL, "http://")
	return b
}

func (b *backend) requests() []seen {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]seen(nil), b.reqs...)
}

// only returns the single request the backend received.
func (b *backend) only(t *testing.T) seen {
	t.Helper()
	reqs := b.requests()
	if len(reqs) != 1 {
		t.Fatalf("backend %s received %d requests, want 1", b.name, len(reqs))
	}
	return reqs[0]
}

// deadAddr is an address nothing listens on.
func deadAddr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	addr := l.Addr().String()
	l.Close()
	return addr
}

func putServers(fake *couchtest.Fake, doc map[string]any) {
	fake.Put(consts.ConfigDB, consts.ServersDoc, doc)
}

func putSession(fake *couchtest.Fake, id, username string) {
	fake.Put(consts.SessionsDB, id, map[string]any{
		"username": username,
		"expiryAt": time.Now().Add(time.Hour).Format(time.RFC3339),
	})
}

func do(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func wantStatus(t *testing.T, rec *httptest.ResponseRecorder, want int) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("status = %d, want %d (body: %q)", rec.Code, want, rec.Body.String())
	}
}

// ---- api ----

func TestAPIForwardsRequestToLogicServer(t *testing.T) {
	rt, fake := newTestRouter(t)
	logikk := newBackend(t, "logikk")
	putServers(fake, map[string]any{"logikk": []string{logikk.addr}})

	req := httptest.NewRequest(http.MethodPost, "/api/login?next=%2Flobby", strings.NewReader(`{"username":"ola"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := do(routes(rt, false), req)

	// The backend's answer comes back unchanged.
	wantStatus(t, rec, http.StatusAccepted)
	if got := rec.Body.String(); got != "hello from logikk" {
		t.Errorf("body = %q, want the backend's body", got)
	}
	if got := rec.Header().Get("X-Backend"); got != "logikk" {
		t.Errorf("X-Backend = %q, want logikk", got)
	}

	// The backend got the request unchanged.
	got := logikk.only(t)
	if got.Method != http.MethodPost || got.Path != "/api/login" || got.Query != "next=%2Flobby" {
		t.Errorf("backend saw %s %s?%s, want POST /api/login?next=%%2Flobby", got.Method, got.Path, got.Query)
	}
	if got.Body != `{"username":"ola"}` {
		t.Errorf("backend body = %q", got.Body)
	}
	if ct := got.Header.Get("Content-Type"); ct != "application/json" {
		t.Errorf("backend Content-Type = %q, want application/json", ct)
	}
}

func TestAPISpreadsRequestsOverLogicServers(t *testing.T) {
	rt, fake := newTestRouter(t)
	a, b := newBackend(t, "logikk-a"), newBackend(t, "logikk-b")
	putServers(fake, map[string]any{"logikk": []string{a.addr, b.addr}})
	h := routes(rt, false)

	var order []string
	for i := 0; i < 4; i++ {
		rec := do(h, httptest.NewRequest(http.MethodGet, "/api/me", nil))
		wantStatus(t, rec, http.StatusAccepted)
		order = append(order, rec.Header().Get("X-Backend"))
	}

	if got, want := strings.Join(order, ","), "logikk-a,logikk-b,logikk-a,logikk-b"; got != want {
		t.Errorf("backends used = %s, want %s", got, want)
	}
}

func TestAPIUnavailable(t *testing.T) {
	t.Run("no config document", func(t *testing.T) {
		rt, _ := newTestRouter(t)
		rec := do(routes(rt, false), httptest.NewRequest(http.MethodGet, "/api/me", nil))
		wantStatus(t, rec, http.StatusServiceUnavailable)
	})

	t.Run("no logikk servers configured", func(t *testing.T) {
		rt, fake := newTestRouter(t)
		putServers(fake, map[string]any{"logikk": []string{}})
		rec := do(routes(rt, false), httptest.NewRequest(http.MethodGet, "/api/me", nil))
		wantStatus(t, rec, http.StatusServiceUnavailable)
	})

	t.Run("database down", func(t *testing.T) {
		rt, fake := newTestRouter(t)
		fake.SetDown(true)
		rec := do(routes(rt, false), httptest.NewRequest(http.MethodGet, "/api/me", nil))
		wantStatus(t, rec, http.StatusServiceUnavailable)
	})

	t.Run("logic server not answering", func(t *testing.T) {
		rt, fake := newTestRouter(t)
		putServers(fake, map[string]any{"logikk": []string{deadAddr(t)}})
		rec := do(routes(rt, false), httptest.NewRequest(http.MethodGet, "/api/me", nil))
		wantStatus(t, rec, http.StatusBadGateway)
	})
}

// ---- queue ----

func TestQueueForwardsToMatchmakerForGame(t *testing.T) {
	rt, fake := newTestRouter(t)
	ttt, chess := newBackend(t, "mm-tictactoe"), newBackend(t, "mm-chess")
	putServers(fake, map[string]any{
		"matchmaker":     []string{ttt.addr, chess.addr},
		"matchmakertype": []string{"TicTacToe", "Chess"},
	})
	h := routes(rt, false)

	// The game name in the URL is matched case-insensitively.
	rec := do(h, httptest.NewRequest(http.MethodGet, "/queue/tictactoe", nil))
	wantStatus(t, rec, http.StatusAccepted)
	if got := rec.Header().Get("X-Backend"); got != "mm-tictactoe" {
		t.Errorf("/queue/tictactoe went to %q, want mm-tictactoe", got)
	}
	if got := ttt.only(t); got.Path != "/queue/tictactoe" {
		t.Errorf("matchmaker saw path %q, want /queue/tictactoe", got.Path)
	}

	rec = do(h, httptest.NewRequest(http.MethodGet, "/queue/chess", nil))
	wantStatus(t, rec, http.StatusAccepted)
	if got := rec.Header().Get("X-Backend"); got != "mm-chess" {
		t.Errorf("/queue/chess went to %q, want mm-chess", got)
	}
}

func TestQueueUnknownGameIs404(t *testing.T) {
	rt, fake := newTestRouter(t)
	mm := newBackend(t, "mm")
	putServers(fake, map[string]any{
		"matchmaker":     []string{mm.addr},
		"matchmakertype": []string{"TicTacToe"},
	})

	rec := do(routes(rt, false), httptest.NewRequest(http.MethodGet, "/queue/ludo", nil))
	wantStatus(t, rec, http.StatusNotFound)
	if !strings.Contains(rec.Body.String(), "unknown game") {
		t.Errorf("body = %q, want it to say unknown game", rec.Body.String())
	}
	if n := len(mm.requests()); n != 0 {
		t.Errorf("matchmaker received %d requests, want 0", n)
	}
}

func TestQueueUnavailable(t *testing.T) {
	t.Run("database down", func(t *testing.T) {
		rt, fake := newTestRouter(t)
		fake.SetDown(true)
		rec := do(routes(rt, false), httptest.NewRequest(http.MethodGet, "/queue/tictactoe", nil))
		wantStatus(t, rec, http.StatusServiceUnavailable)
	})

	t.Run("matchmaker not answering", func(t *testing.T) {
		rt, fake := newTestRouter(t)
		putServers(fake, map[string]any{
			"matchmaker":     []string{deadAddr(t)},
			"matchmakertype": []string{"TicTacToe"},
		})
		rec := do(routes(rt, false), httptest.NewRequest(http.MethodGet, "/queue/tictactoe", nil))
		wantStatus(t, rec, http.StatusBadGateway)
	})
}

func TestQueueOnlyAcceptsGET(t *testing.T) {
	rt, fake := newTestRouter(t)
	mm := newBackend(t, "mm")
	putServers(fake, map[string]any{
		"matchmaker":     []string{mm.addr},
		"matchmakertype": []string{"TicTacToe"},
	})

	rec := do(routes(rt, false), httptest.NewRequest(http.MethodPost, "/queue/tictactoe", nil))
	wantStatus(t, rec, http.StatusMethodNotAllowed)
	if n := len(mm.requests()); n != 0 {
		t.Errorf("matchmaker received %d requests, want 0", n)
	}
}

// ---- play ----

func TestPlayForwardsToServerOwningMatch(t *testing.T) {
	rt, fake := newTestRouter(t)
	one, two := newBackend(t, "spill-1"), newBackend(t, "spill-2")
	fake.Put(consts.MatchesDB, "m1", map[string]any{"server": one.addr, "status": "active"})
	fake.Put(consts.MatchesDB, "m2", map[string]any{"server": two.addr, "status": "created"})
	h := routes(rt, false)

	rec := do(h, httptest.NewRequest(http.MethodGet, "/play/m1", nil))
	wantStatus(t, rec, http.StatusAccepted)
	if got := rec.Header().Get("X-Backend"); got != "spill-1" {
		t.Errorf("/play/m1 went to %q, want spill-1", got)
	}
	if got := one.only(t); got.Path != "/play/m1" {
		t.Errorf("spillserver saw path %q, want /play/m1", got.Path)
	}

	rec = do(h, httptest.NewRequest(http.MethodGet, "/play/m2", nil))
	wantStatus(t, rec, http.StatusAccepted)
	if got := rec.Header().Get("X-Backend"); got != "spill-2" {
		t.Errorf("/play/m2 went to %q, want spill-2", got)
	}
}

func TestPlayNotFound(t *testing.T) {
	rt, fake := newTestRouter(t)
	spill := newBackend(t, "spill")
	fake.Put(consts.MatchesDB, "done", map[string]any{"server": spill.addr, "status": "finished"})
	fake.Put(consts.MatchesDB, "unassigned", map[string]any{"status": "created"})
	h := routes(rt, false)

	for _, id := range []string{"no-such-match", "done", "unassigned"} {
		rec := do(h, httptest.NewRequest(http.MethodGet, "/play/"+id, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("/play/%s: status = %d, want 404", id, rec.Code)
		}
	}
	if n := len(spill.requests()); n != 0 {
		t.Errorf("spillserver received %d requests, want 0", n)
	}
}

func TestPlayUnavailable(t *testing.T) {
	t.Run("database down", func(t *testing.T) {
		rt, fake := newTestRouter(t)
		fake.SetDown(true)
		rec := do(routes(rt, false), httptest.NewRequest(http.MethodGet, "/play/m1", nil))
		wantStatus(t, rec, http.StatusServiceUnavailable)
	})

	t.Run("spillserver not answering", func(t *testing.T) {
		rt, fake := newTestRouter(t)
		fake.Put(consts.MatchesDB, "m1", map[string]any{"server": deadAddr(t), "status": "active"})
		rec := do(routes(rt, false), httptest.NewRequest(http.MethodGet, "/play/m1", nil))
		wantStatus(t, rec, http.StatusBadGateway)
	})
}

// ---- authentication in front of the handlers ----

func TestAuthenticatedRequestCarriesUserID(t *testing.T) {
	rt, fake := newTestRouter(t)
	logikk := newBackend(t, "logikk")
	putServers(fake, map[string]any{"logikk": []string{logikk.addr}})
	putSession(fake, "tok-1", "ola")

	req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	req.AddCookie(&http.Cookie{Name: consts.SessionCookie, Value: "tok-1"})
	req.Header.Set("X-User-ID", "admin") // a client trying to pick its own identity
	rec := do(routes(rt, true), req)

	wantStatus(t, rec, http.StatusAccepted)
	if got := logikk.only(t).Header.Values("X-User-ID"); len(got) != 1 || got[0] != "ola" {
		t.Errorf("backend X-User-ID = %v, want exactly [ola]", got)
	}
}

func TestUnauthenticatedRequestNeverReachesBackend(t *testing.T) {
	rt, fake := newTestRouter(t)
	b := newBackend(t, "backend")
	putServers(fake, map[string]any{
		"logikk":         []string{b.addr},
		"matchmaker":     []string{b.addr},
		"matchmakertype": []string{"TicTacToe"},
	})
	fake.Put(consts.MatchesDB, "m1", map[string]any{"server": b.addr, "status": "active"})
	h := routes(rt, true)

	for _, path := range []string{"/api/me", "/queue/tictactoe", "/play/m1"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("X-User-ID", "admin")
		if rec := do(h, req); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s: status = %d, want 401", path, rec.Code)
		}
	}
	if n := len(b.requests()); n != 0 {
		t.Errorf("backend received %d requests, want 0", n)
	}
}

// ---- proxy ----

// Requests that are proxied without authentication (login, register) must not
// be able to claim an identity.
func TestProxyStripsClientSuppliedUserID(t *testing.T) {
	b := newBackend(t, "backend")
	req := httptest.NewRequest(http.MethodPost, "/api/login", nil)
	req.Header.Set("X-User-ID", "admin")

	rec := httptest.NewRecorder()
	NewProxy().To(rec, req, b.addr)

	wantStatus(t, rec, http.StatusAccepted)
	if got := b.only(t).Header.Values("X-User-ID"); len(got) != 0 {
		t.Errorf("backend X-User-ID = %v, want none", got)
	}
}

func TestProxySetsUserIDFromContext(t *testing.T) {
	b := newBackend(t, "backend")
	req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	req = req.WithContext(authentication.WithUser(req.Context(), "kari"))

	rec := httptest.NewRecorder()
	NewProxy().To(rec, req, b.addr)

	wantStatus(t, rec, http.StatusAccepted)
	if got := b.only(t).Header.Get("X-User-ID"); got != "kari" {
		t.Errorf("backend X-User-ID = %q, want kari", got)
	}
}

func TestProxyKeepsHostAndSetsForwardedHeaders(t *testing.T) {
	b := newBackend(t, "backend")
	req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	req.Host = "spill.example.no"
	req.RemoteAddr = "203.0.113.7:51000"
	req.Header.Set("X-Forwarded-For", "1.2.3.4") // spoofed by the client
	req.Header.Set("X-Forwarded-Host", "evil.example")

	rec := httptest.NewRecorder()
	NewProxy().To(rec, req, b.addr)
	wantStatus(t, rec, http.StatusAccepted)

	got := b.only(t)
	if got.Host != "spill.example.no" {
		t.Errorf("backend Host = %q, want the original spill.example.no", got.Host)
	}
	if v := got.Header.Get("X-Forwarded-For"); v != "203.0.113.7" {
		t.Errorf("X-Forwarded-For = %q, want only the real client 203.0.113.7", v)
	}
	if v := got.Header.Get("X-Forwarded-Host"); v != "spill.example.no" {
		t.Errorf("X-Forwarded-Host = %q, want spill.example.no", v)
	}
	if v := got.Header.Get("X-Forwarded-Proto"); v != "http" {
		t.Errorf("X-Forwarded-Proto = %q, want http", v)
	}
}

func TestProxyBadTargetIs502(t *testing.T) {
	t.Run("nothing listening", func(t *testing.T) {
		rec := httptest.NewRecorder()
		NewProxy().To(rec, httptest.NewRequest(http.MethodGet, "/api/me", nil), deadAddr(t))
		wantStatus(t, rec, http.StatusBadGateway)
	})

	t.Run("unparsable address", func(t *testing.T) {
		rec := httptest.NewRecorder()
		NewProxy().To(rec, httptest.NewRequest(http.MethodGet, "/api/me", nil), "not a host:80")
		wantStatus(t, rec, http.StatusBadGateway)
	})

	t.Run("no target on the request", func(t *testing.T) {
		rec := httptest.NewRecorder()
		NewProxy().rp.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/me", nil))
		wantStatus(t, rec, http.StatusBadGateway)
	})
}

// ---- WebSocket ----

// A WebSocket starts as an HTTP request with "Upgrade: websocket"; after the
// backend answers 101 the connection becomes a raw two-way byte stream. This
// test opens such a connection through the router (with authentication) and
// checks that bytes flow both ways.
func TestPlayProxiesWebSocketUpgrade(t *testing.T) {
	rt, fake := newTestRouter(t)

	headers := make(chan http.Header, 1)
	spill := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
			http.Error(w, "expected a websocket upgrade", http.StatusBadRequest)
			return
		}
		headers <- r.Header.Clone()

		conn, buf, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Errorf("hijack: %v", err)
			return
		}
		defer conn.Close()
		fmt.Fprint(buf, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n\r\n")
		buf.Flush()

		// Echo every line back with a prefix until the client hangs up.
		for {
			line, err := buf.ReadString('\n')
			if err != nil {
				return
			}
			fmt.Fprint(buf, "echo: "+line)
			buf.Flush()
		}
	}))
	t.Cleanup(spill.Close)

	fake.Put(consts.MatchesDB, "m1", map[string]any{
		"server": strings.TrimPrefix(spill.URL, "http://"),
		"status": "active",
	})
	putSession(fake, "tok-1", "ola")

	front := httptest.NewServer(logging(routes(rt, true)))
	t.Cleanup(front.Close)

	conn, err := net.Dial("tcp", strings.TrimPrefix(front.URL, "http://"))
	if err != nil {
		t.Fatalf("dial router: %v", err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(10 * time.Second))

	fmt.Fprint(conn, "GET /play/m1 HTTP/1.1\r\n"+
		"Host: spill.example.no\r\n"+
		"Connection: Upgrade\r\n"+
		"Upgrade: websocket\r\n"+
		"Sec-WebSocket-Version: 13\r\n"+
		"Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\n"+
		"X-User-ID: admin\r\n"+
		"Cookie: "+consts.SessionCookie+"=tok-1\r\n\r\n")

	rd := bufio.NewReader(conn)
	resp, err := http.ReadResponse(rd, nil)
	if err != nil {
		t.Fatalf("read upgrade response: %v", err)
	}
	if resp.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("status = %d, want 101", resp.StatusCode)
	}

	// What the spillserver saw of the handshake.
	h := <-headers
	if got := h.Values("X-User-ID"); len(got) != 1 || got[0] != "ola" {
		t.Errorf("spillserver X-User-ID = %v, want exactly [ola]", got)
	}
	if got := h.Get("Sec-WebSocket-Key"); got != "dGhlIHNhbXBsZSBub25jZQ==" {
		t.Errorf("Sec-WebSocket-Key = %q, want it passed through", got)
	}

	// Bytes flow both ways, more than once.
	for _, msg := range []string{"first move", "second move"} {
		fmt.Fprint(conn, msg+"\n")
		line, err := rd.ReadString('\n')
		if err != nil {
			t.Fatalf("read echo of %q: %v", msg, err)
		}
		if line != "echo: "+msg+"\n" {
			t.Errorf("got %q, want %q", line, "echo: "+msg+"\n")
		}
	}
}

func TestWebSocketWithoutSessionIs401(t *testing.T) {
	rt, fake := newTestRouter(t)
	spill := newBackend(t, "spill")
	fake.Put(consts.MatchesDB, "m1", map[string]any{"server": spill.addr, "status": "active"})

	req := httptest.NewRequest(http.MethodGet, "/play/m1", nil)
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "websocket")
	req.Header.Set("Accept", "text/html") // even then: no redirect for a WebSocket
	rec := do(routes(rt, true), req)

	wantStatus(t, rec, http.StatusUnauthorized)
	if n := len(spill.requests()); n != 0 {
		t.Errorf("spillserver received %d requests, want 0", n)
	}
}

// ---- logging ----

func TestLoggingPassesRequestAndResponseThrough(t *testing.T) {
	var gotPath string
	h := logging(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("X-Test", "yes")
		w.WriteHeader(http.StatusTeapot)
		fmt.Fprint(w, "short and stout")
	}))

	rec := do(h, httptest.NewRequest(http.MethodGet, "/some/page", nil))

	if gotPath != "/some/page" {
		t.Errorf("inner handler saw path %q, want /some/page", gotPath)
	}
	wantStatus(t, rec, http.StatusTeapot)
	if rec.Header().Get("X-Test") != "yes" || rec.Body.String() != "short and stout" {
		t.Errorf("response changed by logging: header %q body %q", rec.Header().Get("X-Test"), rec.Body.String())
	}
}
