package manager

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"matchmaker/internal/consts"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ----------------------------------------------------
// Helpers
// ----------------------------------------------------

func newTestManager() *Manager {
	return NewManager(nil)
}

// fixedServers stands in for the game servers from config/servers.
type fixedServers struct {
	addrs  []string
	err    error
	failed []string
	ok     []string
}

func (f *fixedServers) Candidates(context.Context, string) ([]string, error) {
	return f.addrs, f.err
}

func (f *fixedServers) MarkFailed(addr string) { f.failed = append(f.failed, addr) }
func (f *fixedServers) MarkOK(addr string)     { f.ok = append(f.ok, addr) }

// addrOf returns host:port of a test server, the way config/servers has it.
func addrOf(server *httptest.Server) string {
	return strings.TrimPrefix(server.URL, "http://")
}

func twoQueuedPlayers(m *Manager) (*Client, *Client) {
	a := &Client{playerID: "a", egress: make(chan []byte, 2)}
	b := &Client{playerID: "b", egress: make(chan []byte, 2)}

	m.addClient(a)
	m.addClient(b)

	return a, b
}

func newTestClient(m *Manager, playerID string) *Client {
	serverConn, clientConn := websocketConnPair()

	c := NewClient(serverConn, m)
	c.playerID = playerID
	m.addClient(c)

	// Keep the client-side connection available for cleanup.
	_ = clientConn.Close()

	return c
}

func websocketConnPair() (*websocket.Conn, *websocket.Conn) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upgrader := websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool { return true },
		}

		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}

		// Keep connection alive until the client closes.
		go func() {
			for {
				if _, _, err := conn.ReadMessage(); err != nil {
					conn.Close()
					return
				}
			}
		}()
	}))

	url := "ws" + server.URL[len("http"):]

	clientConn, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		server.Close()
		panic(err)
	}

	// The server connection is normally managed by the handler.
	// This helper is intentionally replaced by the test helper below.
	return clientConn, clientConn
}

// ----------------------------------------------------
// addClient
// ----------------------------------------------------

func TestAddClient(t *testing.T) {
	m := newTestManager()

	c := &Client{playerID: "player-1"}

	m.addClient(c)

	m.mu.RLock()
	defer m.mu.RUnlock()

	assert.True(t, m.clients[c])
}

// ----------------------------------------------------
// removeClient
// ----------------------------------------------------

func TestRemoveClient(t *testing.T) {
	m := newTestManager()

	c := &Client{playerID: "player-1"}
	m.addClient(c)

	m.removeClient(c)

	m.mu.RLock()
	defer m.mu.RUnlock()

	assert.False(t, m.clients[c])
}

func TestRemoveClientRemovesWaitingPlayer(t *testing.T) {
	m := newTestManager()

	c := &Client{playerID: "player-1"}
	m.addClient(c)

	m.mu.Lock()
	m.waiting["chess"] = c
	m.mu.Unlock()

	m.removeClient(c)

	m.mu.RLock()
	defer m.mu.RUnlock()

	assert.NotContains(t, m.waiting, "chess")
}

func TestRemoveClientDisconnectsOpponent(t *testing.T) {
	m := newTestManager()

	a := &Client{
		playerID: "player-a",
		egress:   make(chan []byte, 10),
	}

	b := &Client{
		playerID: "player-b",
		egress:   make(chan []byte, 10),
	}

	m.addClient(a)
	m.addClient(b)

	session := &Session{
		ID:      "session-1",
		Players: [2]*Client{a, b},
	}

	m.mu.Lock()
	m.session[session.ID] = session

	a.session = session
	a.playerIndex = 0

	b.session = session
	b.playerIndex = 1
	m.mu.Unlock()

	m.removeClient(a)

	assert.Nil(t, a.session)
	assert.Nil(t, b.session)

	select {
	case data := <-b.egress:
		var msg Message
		require.NoError(t, json.Unmarshal(data, &msg))
		assert.Equal(t, "session.opponent_disconnected", msg.Type)
		assert.Equal(t, "session-1", msg.SessionID)
	default:
		t.Fatal("expected opponent disconnect notification")
	}
}

// ----------------------------------------------------
// send
// ----------------------------------------------------

func TestSend(t *testing.T) {
	m := newTestManager()

	c := &Client{
		id:     "client-1",
		egress: make(chan []byte, 1),
	}

	msg := Message{
		Type: "test.message",
	}

	m.send(c, msg)

	data := <-c.egress

	var received Message
	require.NoError(t, json.Unmarshal(data, &received))
	assert.Equal(t, msg.Type, received.Type)
}

func TestSendFullQueue(t *testing.T) {
	m := newTestManager()

	c := &Client{
		id:     "client-1",
		egress: make(chan []byte, 1),
	}

	c.egress <- []byte("existing")

	m.send(c, Message{Type: "test.message"})

	assert.Equal(t, 1, len(c.egress))
}

// ----------------------------------------------------
// undoSession
// ----------------------------------------------------

func TestUndoSession(t *testing.T) {
	m := newTestManager()

	a := &Client{playerID: "a"}
	b := &Client{playerID: "b"}

	session := &Session{
		ID:      "session-1",
		Players: [2]*Client{a, b},
	}

	m.mu.Lock()
	m.session[session.ID] = session
	a.session = session
	b.session = session
	m.mu.Unlock()

	m.undoSession(session)

	m.mu.RLock()
	defer m.mu.RUnlock()

	assert.NotContains(t, m.session, session.ID)
	assert.Nil(t, a.session)
	assert.Nil(t, b.session)
}

// ----------------------------------------------------
// joinSession
// ----------------------------------------------------

func TestJoinSessionFirstPlayerWaits(t *testing.T) {
	m := newTestManager()

	c := &Client{
		playerID: "player-1",
		egress:   make(chan []byte, 1),
	}

	m.addClient(c)

	m.joinSession(c, "chess")

	assert.Equal(t, c, m.waiting["chess"])

	data := <-c.egress

	var msg Message
	require.NoError(t, json.Unmarshal(data, &msg))
	assert.Equal(t, "session.waiting", msg.Type)
}

func TestJoinSessionMatchesTwoPlayers(t *testing.T) {
	m := newTestManager()

	a := &Client{
		playerID: "player-a",
		egress:   make(chan []byte, 10),
	}

	b := &Client{
		playerID: "player-b",
		egress:   make(chan []byte, 10),
	}

	m.addClient(a)
	m.addClient(b)

	// First player joins and waits.
	m.joinSession(a, "chess")

	data := <-a.egress

	var waitingMsg Message
	require.NoError(t, json.Unmarshal(data, &waitingMsg))
	assert.Equal(t, "session.waiting", waitingMsg.Type)

	// Second player joins and creates a session.
	m.joinSession(b, "chess")

	require.NotNil(t, a.session)
	require.NotNil(t, b.session)

	assert.Equal(t, a.session, b.session)
	assert.Equal(t, "chess", a.session.Game)

	assert.Equal(t, a, a.session.Players[0])
	assert.Equal(t, b, a.session.Players[1])

	assert.Equal(t, 0, a.playerIndex)
	assert.Equal(t, 1, b.playerIndex)

	assert.Empty(t, m.waiting)

	// Both players should now receive session.ready.
	for _, c := range []*Client{a, b} {
		data := <-c.egress

		var msg Message
		require.NoError(t, json.Unmarshal(data, &msg))

		assert.Equal(t, "session.ready", msg.Type)
		assert.NotEmpty(t, msg.SessionID)
	}
}

func TestJoinSessionIgnoresUnregisteredClient(t *testing.T) {
	m := newTestManager()

	c := &Client{
		playerID: "player-1",
		egress:   make(chan []byte, 1),
	}

	m.joinSession(c, "chess")

	assert.Nil(t, c.session)
	assert.Empty(t, m.waiting)
}

func TestJoinSessionCannotJoinTwice(t *testing.T) {
	m := newTestManager()

	a := &Client{
		playerID: "a",
		egress:   make(chan []byte, 2),
	}

	b := &Client{
		playerID: "b",
		egress:   make(chan []byte, 2),
	}

	m.addClient(a)
	m.addClient(b)

	m.joinSession(a, "chess")
	m.joinSession(b, "chess")

	session := a.session

	m.joinSession(a, "checkers")

	assert.Equal(t, session, a.session)
	assert.NotContains(t, m.waiting, "checkers")
}

// ----------------------------------------------------
// relay
// ----------------------------------------------------

func TestRelay(t *testing.T) {
	m := newTestManager()

	a := &Client{
		playerID: "player-a",
		egress:   make(chan []byte, 1),
	}

	b := &Client{
		playerID: "player-b",
		egress:   make(chan []byte, 1),
	}

	m.addClient(a)
	m.addClient(b)

	session := &Session{
		ID:      "session-1",
		Players: [2]*Client{a, b},
	}

	a.session = session
	a.playerIndex = 0

	b.session = session
	b.playerIndex = 1

	msg := Message{
		Type:    "game.message",
		Payload: json.RawMessage(`{"move":"e2e4"}`),
	}

	m.relay(a, msg)

	data := <-b.egress

	var received Message
	require.NoError(t, json.Unmarshal(data, &received))

	assert.Equal(t, "game.message", received.Type)
	assert.Equal(t, "session-1", received.SessionID)
	assert.Equal(t, "player-a", received.PlayerID)
	assert.Equal(t, 0, received.PlayerIndex)
	assert.JSONEq(t, `{"move":"e2e4"}`, string(received.Payload))
}

func TestRelayIgnoresClientWithoutSession(t *testing.T) {
	m := newTestManager()

	c := &Client{
		playerID: "player-a",
		egress:   make(chan []byte, 1),
	}

	m.addClient(c)

	m.relay(c, Message{Type: "game.message"})

	assert.Empty(t, c.egress)
}

func TestRelayIgnoresUnregisteredClient(t *testing.T) {
	m := newTestManager()

	c := &Client{
		playerID: "player-a",
		egress:   make(chan []byte, 1),
	}

	m.relay(c, Message{Type: "game.message"})

	assert.Empty(t, c.egress)
}

// ----------------------------------------------------
// handleMessage
// ----------------------------------------------------

func TestHandleMessageUnknownType(t *testing.T) {
	m := newTestManager()

	c := &Client{
		playerID: "player-1",
		egress:   make(chan []byte, 1),
	}

	m.handleMessage(c, []byte(`{"type":"unknown"}`))

	assert.Empty(t, c.egress)
}

func TestHandleMessageInvalidJSON(t *testing.T) {
	m := newTestManager()

	c := &Client{
		playerID: "player-1",
		egress:   make(chan []byte, 1),
	}

	m.handleMessage(c, []byte(`invalid json`))

	assert.Empty(t, c.egress)
}

func TestHandleMessageSessionJoin(t *testing.T) {
	m := newTestManager()

	c := &Client{
		playerID: "player-1",
		egress:   make(chan []byte, 1),
	}

	m.addClient(c)

	msg := Message{
		Type: "session.join",
		Game: "chess",
	}

	data, err := json.Marshal(msg)
	require.NoError(t, err)

	m.handleMessage(c, data)

	assert.Equal(t, c, m.waiting["chess"])
}

func TestHandleMessageSessionJoinWithoutGame(t *testing.T) {
	m := newTestManager()

	c := &Client{
		playerID: "player-1",
		egress:   make(chan []byte, 1),
	}

	m.addClient(c)

	m.handleMessage(c, []byte(`{"type":"session.join"}`))

	assert.Empty(t, m.waiting)
}

// ----------------------------------------------------
// CreateMatchedSession
// ----------------------------------------------------

func TestCreateMatchedSessionMissingPlayers(t *testing.T) {
	m := newTestManager()

	assert.False(t, m.CreateMatchedSession(
		"player-a",
		"player-b",
		"chess",
	))
}

func TestCreateMatchedSessionSamePlayer(t *testing.T) {
	m := newTestManager()

	a := &Client{
		playerID: "player-a",
		egress:   make(chan []byte, 2),
	}

	m.addClient(a)

	assert.False(t, m.CreateMatchedSession(
		"player-a",
		"player-a",
		"chess",
	))
}

func TestCreateMatchedSessionPlayerAlreadyInSession(t *testing.T) {
	m := newTestManager()

	a := &Client{playerID: "a"}
	b := &Client{playerID: "b"}

	m.addClient(a)
	m.addClient(b)

	a.session = &Session{ID: "existing"}

	assert.False(t, m.CreateMatchedSession("a", "b", "chess"))
}

func TestCreateMatchedSessionServerListNotSetUp(t *testing.T) {
	m := newTestManager()
	a, b := twoQueuedPlayers(m)

	// m.Servers is left empty
	assert.False(t, m.CreateMatchedSession("a", "b", "chess"))

	assert.Nil(t, a.session)
	assert.Nil(t, b.session)
	assert.Empty(t, m.session)
}

func TestCreateMatchedSessionNoGameServerForTheGame(t *testing.T) {
	m := newTestManager()
	a, b := twoQueuedPlayers(m)

	m.Servers = &fixedServers{}

	assert.False(t, m.CreateMatchedSession("a", "b", "chess"))

	assert.Nil(t, a.session)
	assert.Nil(t, b.session)
	assert.Empty(t, m.session)
}

func TestCreateMatchedSessionServerListCannotBeRead(t *testing.T) {
	m := newTestManager()
	a, b := twoQueuedPlayers(m)

	m.Servers = &fixedServers{err: errors.New("database is down")}

	assert.False(t, m.CreateMatchedSession("a", "b", "chess"))

	assert.Nil(t, a.session)
	assert.Nil(t, b.session)
	assert.Empty(t, m.session)
}

func TestCreateMatchedSessionSuccess(t *testing.T) {
	m := newTestManager()

	a := &Client{
		playerID: "a",
		egress:   make(chan []byte, 2),
	}

	b := &Client{
		playerID: "b",
		egress:   make(chan []byte, 2),
	}

	m.addClient(a)
	m.addClient(b)

	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, consts.MATCH_PATH, r.URL.Path)
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))

		var payload CreateMatchRequest
		require.NoError(t, json.NewDecoder(r.Body).Decode(&payload))

		assert.Equal(t, "chess", payload.Game)
		assert.Equal(t, []string{"a", "b"}, payload.Players)
		assert.Equal(t, addrOf(server), payload.Server)

		w.WriteHeader(http.StatusOK)
	}))

	defer server.Close()

	gameServers := &fixedServers{addrs: []string{addrOf(server)}}
	m.Servers = gameServers

	assert.True(t, m.CreateMatchedSession("a", "b", "chess"))
	assert.Equal(t, []string{addrOf(server)}, gameServers.ok)
	assert.Empty(t, gameServers.failed)

	require.NotNil(t, a.session)
	require.NotNil(t, b.session)

	assert.Equal(t, a.session, b.session)
	assert.True(t, a.closeAfterSend)
	assert.True(t, b.closeAfterSend)

	for _, c := range []*Client{a, b} {
		data := <-c.egress

		var msg Message
		require.NoError(t, json.Unmarshal(data, &msg))

		assert.Equal(t, "session.ready", msg.Type)
		assert.NotEmpty(t, msg.SessionID)
	}
}

func TestCreateMatchedSessionServerError(t *testing.T) {
	m := newTestManager()

	a := &Client{playerID: "a", egress: make(chan []byte, 2)}
	b := &Client{playerID: "b", egress: make(chan []byte, 2)}

	m.addClient(a)
	m.addClient(b)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "match rejected", http.StatusInternalServerError)
	}))
	defer server.Close()

	gameServers := &fixedServers{addrs: []string{addrOf(server)}}
	m.Servers = gameServers

	assert.False(t, m.CreateMatchedSession("a", "b", "chess"))

	assert.Nil(t, a.session)
	assert.Nil(t, b.session)
	assert.Empty(t, m.session)

	// An error from the game server itself counts as "did not answer"
	assert.Equal(t, []string{addrOf(server)}, gameServers.failed)
}

func TestCreateMatchedSessionTriesTheNextServer(t *testing.T) {
	cases := map[string]func() *httptest.Server{
		"first server is not running": func() *httptest.Server {
			server := httptest.NewServer(http.NotFoundHandler())
			server.Close()
			return server
		},
		"first server answers with an error of its own": func() *httptest.Server {
			return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "Failed to save match", http.StatusInternalServerError)
			}))
		},
		"first server does not answer in time": func() *httptest.Server {
			return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				time.Sleep(300 * time.Millisecond)
			}))
		},
	}

	for name, newBrokenServer := range cases {
		t.Run(name, func(t *testing.T) {
			m := newTestManager()
			m.httpClient.Timeout = 100 * time.Millisecond
			a, b := twoQueuedPlayers(m)

			broken := newBrokenServer()
			defer broken.Close()

			var working *httptest.Server
			working = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var payload CreateMatchRequest
				require.NoError(t, json.NewDecoder(r.Body).Decode(&payload))

				assert.Equal(t, addrOf(working), payload.Server)

				w.WriteHeader(http.StatusCreated)
			}))
			defer working.Close()

			gameServers := &fixedServers{addrs: []string{addrOf(broken), addrOf(working)}}
			m.Servers = gameServers

			assert.True(t, m.CreateMatchedSession("a", "b", "chess"))

			assert.Equal(t, []string{addrOf(broken)}, gameServers.failed)
			assert.Equal(t, []string{addrOf(working)}, gameServers.ok)

			require.NotNil(t, a.session)
			assert.Equal(t, a.session, b.session)
		})
	}
}

func TestCreateMatchedSessionGivesUpWhenEveryServerFails(t *testing.T) {
	m := newTestManager()
	a, b := twoQueuedPlayers(m)

	newFailing := func() *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "broken", http.StatusInternalServerError)
		}))
	}
	first, second := newFailing(), newFailing()
	defer first.Close()
	defer second.Close()

	gameServers := &fixedServers{addrs: []string{addrOf(first), addrOf(second)}}
	m.Servers = gameServers

	assert.False(t, m.CreateMatchedSession("a", "b", "chess"))

	// Each server is tried once
	assert.Equal(t, []string{addrOf(first), addrOf(second)}, gameServers.failed)
	assert.Empty(t, gameServers.ok)

	assert.Nil(t, a.session)
	assert.Nil(t, b.session)
	assert.Empty(t, m.session)
}

// A game server that answers no (4xx) is not left out, and no other server is tried.
func TestCreateMatchedSessionRejectionIsNotSentToTheNextServer(t *testing.T) {
	for _, status := range []int{http.StatusConflict, http.StatusBadRequest} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			m := newTestManager()
			a, b := twoQueuedPlayers(m)

			rejecting := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "no", status)
			}))
			defer rejecting.Close()

			secondWasAsked := false
			second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				secondWasAsked = true
				w.WriteHeader(http.StatusCreated)
			}))
			defer second.Close()

			gameServers := &fixedServers{addrs: []string{addrOf(rejecting), addrOf(second)}}
			m.Servers = gameServers

			assert.False(t, m.CreateMatchedSession("a", "b", "chess"))

			assert.False(t, secondWasAsked)
			assert.Empty(t, gameServers.failed)
			assert.Empty(t, gameServers.ok)

			assert.Nil(t, a.session)
			assert.Nil(t, b.session)
			assert.Empty(t, m.session)
		})
	}
}

// ----------------------------------------------------
// ServeWS
// ----------------------------------------------------

func TestServeWSRequiresPlayerID(t *testing.T) {
	m := newTestManager()

	req := httptest.NewRequest(http.MethodGet, "/ws", nil)
	rec := httptest.NewRecorder()

	m.ServeWS(rec, req, "chess", nil)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestServeWSQueueFailure(t *testing.T) {
	m := newTestManager()

	req := httptest.NewRequest(
		http.MethodGet,
		"/ws?player_id=player-1",
		nil,
	)

	rec := httptest.NewRecorder()

	m.ServeWS(rec, req, "chess", nil)

	// A nil queue handler may panic if the WebSocket
	// connection is successfully upgraded.
}

// ----------------------------------------------------
// Concurrent operations
// ----------------------------------------------------

func TestConcurrentAddRemoveClient(t *testing.T) {
	m := newTestManager()

	var wg sync.WaitGroup

	for i := 0; i < 100; i++ {
		wg.Add(1)

		go func(i int) {
			defer wg.Done()

			c := &Client{
				playerID: "player",
				egress:   make(chan []byte, 1),
			}

			m.addClient(c)
			m.removeClient(c)
		}(i)
	}

	wg.Wait()

	m.mu.RLock()
	defer m.mu.RUnlock()

	assert.Empty(t, m.clients)
}

// ----------------------------------------------------
// Session ID
// ----------------------------------------------------

func TestNewID(t *testing.T) {
	id1 := newID()
	id2 := newID()

	assert.NotEmpty(t, id1)
	assert.NotEmpty(t, id2)
	assert.Len(t, id1, 32)
	assert.NotEqual(t, id1, id2)
}
