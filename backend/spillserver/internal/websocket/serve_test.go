package websocket

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	ws "github.com/gorilla/websocket"
)

// websocketURL builds the URL used by the httptest WebSocket server.
func websocketURL(server *httptest.Server, matchID string) string {
	return "ws" + strings.TrimPrefix(server.URL, "http") + "/play/" + matchID
}

// dialAsUser performs a test handshake with the identity header used by ServeWS.
func dialAsUser(t *testing.T, url, username string) (*ws.Conn, *http.Response, error) {
	t.Helper()

	headers := make(http.Header)
	if username != "" {
		headers.Set("X-User-ID", username)
	}
	return ws.DefaultDialer.Dial(url, headers)
}

// readWebsocketMessage reads a server event with a bounded wait to prevent hanging tests.
func readWebsocketMessage(t *testing.T, conn *ws.Conn) Message {
	t.Helper()

	if err := conn.SetReadDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	var message Message
	if err := conn.ReadJSON(&message); err != nil {
		t.Fatalf("could not read WebSocket message: %v", err)
	}
	return message
}

// TestServeWSAuthenticatesMatchPlayers verifies identity and match-membership checks at the HTTP boundary.
func TestServeWSAuthenticatesMatchPlayers(t *testing.T) {
	manager := NewManager(nil, nil)
	manager.session["match-1"] = &Session{
		ID:        "match-1",
		PlayerIDs: [2]string{"alice", "bob"},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/play/{matchID}", manager.ServeWS)
	server := httptest.NewServer(mux)
	defer server.Close()

	tests := []struct {
		name     string
		username string
		want     int
	}{
		{name: "missing user identity", want: http.StatusUnauthorized},
		{name: "user is not a match player", username: "mallory", want: http.StatusForbidden},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			conn, response, err := dialAsUser(t, websocketURL(server, "match-1"), test.username)
			if conn != nil {
				_ = conn.Close()
			}
			if err == nil || response == nil {
				t.Fatal("expected the WebSocket handshake to be rejected")
			}
			if response.StatusCode != test.want {
				t.Errorf("handshake status = %d, want %d", response.StatusCode, test.want)
			}
		})
	}
}

// TestServeWSConnectsBothPlayersAndRejectsDuplicateConnection covers a real WebSocket handshake and startup.
func TestServeWSConnectsBothPlayersAndRejectsDuplicateConnection(t *testing.T) {
	manager := NewManager(nil, nil)
	manager.session["match-1"] = &Session{
		ID:        "match-1",
		Game:      "tictactoe",
		PlayerIDs: [2]string{"alice", "bob"},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/play/{matchID}", manager.ServeWS)
	server := httptest.NewServer(mux)

	var alice, bob *ws.Conn
	t.Cleanup(func() {
		if alice != nil {
			_ = alice.Close()
		}
		if bob != nil {
			_ = bob.Close()
		}
		server.Close()
	})

	var response *http.Response
	var err error
	alice, response, err = dialAsUser(t, websocketURL(server, "match-1"), "alice")
	if err != nil {
		t.Fatalf("alice could not connect: %v (response: %v)", err, response)
	}
	waiting := readWebsocketMessage(t, alice)
	if waiting.Type != "session.waiting" || waiting.SessionID != "match-1" {
		t.Fatalf("alice first message = %+v, want session.waiting", waiting)
	}

	duplicate, duplicateResponse, err := dialAsUser(t, websocketURL(server, "match-1"), "alice")
	if duplicate != nil {
		_ = duplicate.Close()
	}
	if err == nil || duplicateResponse == nil || duplicateResponse.StatusCode != http.StatusConflict {
		t.Fatalf("duplicate connection result = (%v, %v), want HTTP %d", err, duplicateResponse, http.StatusConflict)
	}

	bob, response, err = dialAsUser(t, websocketURL(server, "match-1"), "bob")
	if err != nil {
		t.Fatalf("bob could not connect: %v (response: %v)", err, response)
	}
	aliceReady := readWebsocketMessage(t, alice)
	bobReady := readWebsocketMessage(t, bob)
	if aliceReady.Type != "session.ready" || aliceReady.PlayerIndex != 0 ||
		aliceReady.PlayerUsername != "alice" || aliceReady.Opponent != "bob" {
		t.Errorf("alice ready message = %+v", aliceReady)
	}
	if bobReady.Type != "session.ready" || bobReady.PlayerIndex != 1 ||
		bobReady.PlayerUsername != "bob" || bobReady.Opponent != "alice" {
		t.Errorf("bob ready message = %+v", bobReady)
	}
}
