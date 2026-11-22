package websocket

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// newTestClient creates a client with a buffered outbound queue for manager tests.
func newTestClient(id string) *Client {
	return &Client{
		id:     id,
		egress: make(chan []byte, 8),
	}
}

// readQueuedMessage decodes the next message emitted by the manager.
func readQueuedMessage(t *testing.T, client *Client) Message {
	t.Helper()

	select {
	case data := <-client.egress:
		var message Message
		if err := json.Unmarshal(data, &message); err != nil {
			t.Fatalf("could not decode queued message: %v", err)
		}
		return message
	default:
		t.Fatal("expected a queued message")
		return Message{}
	}
}

// TestAttachClientSendsWaitingThenReadyMessages checks each player's view of session startup.
func TestAttachClientSendsWaitingThenReadyMessages(t *testing.T) {
	manager := NewManager(nil, nil)
	session := &Session{ID: "match-1", Game: "tictactoe", PlayerIDs: [2]string{"alice", "bob"}}
	manager.session[session.ID] = session
	alice := newTestClient("alice-client")
	bob := newTestClient("bob-client")

	if status, message := manager.attachClient(alice, session.ID, "alice"); status != 0 {
		t.Fatalf("attaching alice failed with status %d: %s", status, message)
	}
	waiting := readQueuedMessage(t, alice)
	if waiting.Type != "session.waiting" || waiting.SessionID != session.ID {
		t.Errorf("alice first message = %+v, want session.waiting for %s", waiting, session.ID)
	}

	if status, message := manager.attachClient(bob, session.ID, "bob"); status != 0 {
		t.Fatalf("attaching bob failed with status %d: %s", status, message)
	}
	aliceReady := readQueuedMessage(t, alice)
	bobReady := readQueuedMessage(t, bob)
	if !session.Started {
		t.Error("session was not marked started after both players connected")
	}
	if aliceReady.Type != "session.ready" || aliceReady.PlayerIndex != 0 ||
		aliceReady.PlayerUsername != "alice" || aliceReady.Opponent != "bob" {
		t.Errorf("alice ready message = %+v", aliceReady)
	}
	if bobReady.Type != "session.ready" || bobReady.PlayerIndex != 1 ||
		bobReady.PlayerUsername != "bob" || bobReady.Opponent != "alice" {
		t.Errorf("bob ready message = %+v", bobReady)
	}

	if status, _ := manager.attachClient(newTestClient("duplicate"), session.ID, "alice"); status != http.StatusConflict {
		t.Errorf("duplicate player connection status = %d, want %d", status, http.StatusConflict)
	}
}

// TestAttachClientRejectsUnknownMatchAndNonPlayer checks session membership enforcement.
func TestAttachClientRejectsUnknownMatchAndNonPlayer(t *testing.T) {
	manager := NewManager(nil, nil)
	manager.session["match-1"] = &Session{
		ID:        "match-1",
		PlayerIDs: [2]string{"alice", "bob"},
	}

	if status, _ := manager.attachClient(newTestClient("client"), "missing", "alice"); status != http.StatusNotFound {
		t.Errorf("unknown match status = %d, want %d", status, http.StatusNotFound)
	}
	if status, _ := manager.attachClient(newTestClient("client"), "match-1", "mallory"); status != http.StatusForbidden {
		t.Errorf("non-player status = %d, want %d", status, http.StatusForbidden)
	}
}

// TestJoinSessionPairsPlayersAndRelaysOnlyToOpponent covers the in-memory matchmaking path.
func TestJoinSessionPairsPlayersAndRelaysOnlyToOpponent(t *testing.T) {
	manager := NewManager(nil, nil)
	alice := newTestClient("alice-client")
	bob := newTestClient("bob-client")
	manager.clients[alice] = true
	manager.clients[bob] = true
	alice.username = "alice"
	bob.username = "bob"

	manager.handleMessage(alice, []byte(`{"type":"session.join","game":"tictactoe"}`))
	if waiting := readQueuedMessage(t, alice); waiting.Type != "session.waiting" {
		t.Fatalf("first player message = %+v, want session.waiting", waiting)
	}

	manager.handleMessage(bob, []byte(`{"type":"session.join","game":"tictactoe"}`))
	aliceReady := readQueuedMessage(t, alice)
	bobReady := readQueuedMessage(t, bob)
	session := alice.session
	if session == nil || session != bob.session || !session.Started {
		t.Fatal("joining players did not receive the same started session")
	}
	if aliceReady.Type != "session.ready" || bobReady.Type != "session.ready" {
		t.Fatalf("ready messages = (%+v, %+v)", aliceReady, bobReady)
	}

	manager.handleMessage(alice, []byte(`{"type":"game.message","payload":{"move":4}}`))
	relayed := readQueuedMessage(t, bob)
	if relayed.Type != "game.message" || relayed.SessionID != session.ID ||
		relayed.PlayerID != alice.id || relayed.PlayerIndex != 0 ||
		string(relayed.Payload) != `{"move":4}` {
		t.Errorf("relayed message = %+v", relayed)
	}
	select {
	case message := <-alice.egress:
		t.Errorf("sender unexpectedly received its own relay: %s", message)
	default:
	}
}

// TestRegisterPlayerRejectsDuplicateAndChangedIdentity prevents username collisions on active clients.
func TestRegisterPlayerRejectsDuplicateAndChangedIdentity(t *testing.T) {
	manager := NewManager(nil, nil)
	alice := newTestClient("alice-client")
	other := newTestClient("other-client")
	unregistered := newTestClient("unregistered")
	manager.clients[alice] = true
	manager.clients[other] = true
	manager.players["alice"] = alice
	alice.username = "alice"

	if manager.registerPlayer(other, "alice") {
		t.Error("second client registered an already-active username")
	}
	if manager.registerPlayer(alice, "bob") {
		t.Error("client changed its registered username")
	}
	if manager.registerPlayer(unregistered, "carol") {
		t.Error("unregistered client registered a username")
	}
}

// TestRemoveClientNotifiesOpponentAndRemovesSession checks disconnect cleanup for an active game.
func TestRemoveClientNotifiesOpponentAndRemovesSession(t *testing.T) {
	manager := NewManager(nil, nil)
	alice := newTestClient("alice-client")
	bob := newTestClient("bob-client")
	alice.manager, bob.manager = manager, manager
	session := &Session{
		ID:        "match-1",
		PlayerIDs: [2]string{"alice", "bob"},
		Players:   [2]*Client{alice, bob},
		Started:   true,
	}
	alice.username, alice.session, alice.playerIndex = "alice", session, 0
	bob.username, bob.session, bob.playerIndex = "bob", session, 1
	manager.clients[alice], manager.clients[bob] = true, true
	manager.players["alice"], manager.players["bob"] = alice, bob
	manager.session[session.ID] = session

	manager.removeClient(alice)

	// Read under the lock: the other player is cleaned up on another goroutine.
	manager.mu.Lock()
	aliceRegistered := manager.clients[alice] || manager.players["alice"] != nil
	matchActive := manager.session[session.ID] != nil || bob.session != nil
	manager.mu.Unlock()

	if aliceRegistered {
		t.Error("disconnected client remained registered")
	}
	if matchActive {
		t.Error("disconnected match remained active")
	}
	message := readQueuedMessage(t, bob)
	if message.Type != "session.opponent_disconnected" || message.SessionID != session.ID {
		t.Errorf("opponent notification = %+v", message)
	}
	select {
	case _, open := <-bob.egress:
		if open {
			t.Error("remaining player's outgoing channel stayed open")
		}
	case <-time.After(time.Second):
		t.Fatal("remaining player's connection was not cleaned up")
	}
	if _, open := <-alice.egress; open {
		t.Error("disconnected client's outgoing channel was not closed")
	}
}

// TestRemovePendingClientRemovesSession checks an abandoned, not-yet-started match can be retried.
func TestRemovePendingClientRemovesSession(t *testing.T) {
	manager := NewManager(nil, nil)
	alice := newTestClient("alice-client")
	bob := newTestClient("bob-client")
	alice.manager, bob.manager = manager, manager
	session := &Session{
		ID:        "match-1",
		PlayerIDs: [2]string{"alice", "bob"},
		Players:   [2]*Client{alice, bob},
	}
	alice.username, alice.session, alice.playerIndex = "alice", session, 0
	bob.username, bob.session, bob.playerIndex = "bob", session, 1
	manager.clients[alice], manager.clients[bob] = true, true
	manager.players["alice"], manager.players["bob"] = alice, bob
	manager.session[session.ID] = session

	manager.removeClient(alice)

	// Read under the lock: the other player is cleaned up on another goroutine.
	manager.mu.Lock()
	matchActive := manager.session[session.ID] != nil || bob.session != nil
	manager.mu.Unlock()

	if matchActive {
		t.Error("abandoned pending match remained active")
	}
	message := readQueuedMessage(t, bob)
	if message.Type != "session.opponent_disconnected" || message.SessionID != session.ID {
		t.Errorf("opponent notification = %+v", message)
	}
	select {
	case _, open := <-bob.egress:
		if open {
			t.Error("remaining player's outgoing channel stayed open")
		}
	case <-time.After(time.Second):
		t.Fatal("remaining player's connection was not cleaned up")
	}
}

// TestWaitForSessionCleansUpCancelledWaiter avoids waiting for the production timeout.
func TestWaitForSessionCleansUpCancelledWaiter(t *testing.T) {
	manager := NewManager(nil, nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	request := httptest.NewRequest(http.MethodGet, "/play/match-1", nil).WithContext(ctx)

	status, _ := manager.waitForSession(request, "match-1", "alice")
	if status != http.StatusRequestTimeout {
		t.Fatalf("cancelled wait status = %d, want %d", status, http.StatusRequestTimeout)
	}
	if manager.sessionWaiters["match-1"] != 0 {
		t.Errorf("cancelled waiter count = %d, want 0", manager.sessionWaiters["match-1"])
	}
	if manager.sessionChanged["match-1"] != nil {
		t.Error("cancelled wait left an unused session notification channel")
	}
}

// TestWaitForSessionRejectsNonPlayerImmediately checks membership before a WebSocket upgrade.
func TestWaitForSessionRejectsNonPlayerImmediately(t *testing.T) {
	manager := NewManager(nil, nil)
	manager.session["match-1"] = &Session{ID: "match-1", PlayerIDs: [2]string{"alice", "bob"}}
	request := httptest.NewRequest(http.MethodGet, "/play/match-1", nil)

	status, message := manager.waitForSession(request, "match-1", "mallory")
	if status != http.StatusForbidden || !strings.Contains(message, "not a player") {
		t.Errorf("non-player result = (%d, %q)", status, message)
	}
}

// TestChatMessageIsHTMLEscaped ensures chat text cannot inject markup into the opponent's message box.
func TestChatMessageIsHTMLEscaped(t *testing.T) {
	manager := NewManager(nil, nil)
	alice := newTestClient("alice-client")
	bob := newTestClient("bob-client")
	session := &Session{ID: "match-1", Players: [2]*Client{alice, bob}, Started: true}
	alice.session, alice.playerIndex = session, 0
	bob.session, bob.playerIndex = session, 1
	manager.clients[alice] = true
	manager.clients[bob] = true
	manager.session[session.ID] = session

	manager.handleMessage(alice, []byte(
		`{"type":"chat.message","payload":{"text":"<script>alert('x')</script>","meta":["<img src=x onerror=alert(1)>",7]}}`))

	relayed := readQueuedMessage(t, bob)
	var payload struct {
		Text string `json:"text"`
		Meta []any  `json:"meta"`
	}
	if err := json.Unmarshal(relayed.Payload, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Text != "&lt;script&gt;alert(&#39;x&#39;)&lt;/script&gt;" {
		t.Errorf("text = %q", payload.Text)
	}
	if payload.Meta[0] != "&lt;img src=x onerror=alert(1)&gt;" || payload.Meta[1] != float64(7) {
		t.Errorf("meta = %v", payload.Meta)
	}

	// A plain string payload is escaped too, and broken payloads are dropped.
	manager.handleMessage(alice, []byte(`{"type":"chat.message","payload":"<b>hi</b>"}`))
	if got := string(readQueuedMessage(t, bob).Payload); strings.Contains(got, "<") || !strings.Contains(got, "lt;b") {
		t.Errorf("string payload = %s", got)
	}
}
