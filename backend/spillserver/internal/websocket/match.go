package websocket

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"spillserver/internal/consts"
	"spillserver/internal/elo"
	"strings"
	"time"

	"github.com/go-kivik/kivik/v4"
)

func (m *Manager) CreateMatch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req CreateMatchRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON body", http.StatusBadRequest)
		return
	}

	req.ID = strings.TrimSpace(req.ID)
	req.Game = strings.TrimSpace(req.Game)
	if len(req.Players) == 2 {
		req.Players[0] = strings.TrimSpace(req.Players[0])
		req.Players[1] = strings.TrimSpace(req.Players[1])
	}
	if req.ID == "" || req.Game == "" || len(req.Players) != 2 ||
		req.Players[0] == "" || req.Players[1] == "" ||
		req.Players[0] == req.Players[1] {
		http.Error(w, "Invalid match data", http.StatusBadRequest)
		return
	}
	if m.Matches == nil {
		http.Error(w, "Match database is not configured", http.StatusInternalServerError)
		return
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if _, exists := m.session[req.ID]; exists {
		http.Error(w, "Match already exists", http.StatusConflict)
		return
	}
	for _, session := range m.session {
		for _, playerID := range req.Players {
			if sessionPlayerIndex(session, playerID) >= 0 {
				http.Error(w, "One or both players are already in a match", http.StatusConflict)
				return
			}
		}
	}

	server := matchServerAddress(req.Server)
	if server == "" {
		http.Error(w, "The request has no server address and SPILLSERVER_IP is not configured",
			http.StatusInternalServerError)
		return
	}

	doc := MatchDocument{
		ID:      req.ID,
		Game:    req.Game,
		Players: req.Players,
		Status:  "active",
		Server:  server,
	}
	if _, err := m.Matches.Put(r.Context(), req.ID, doc); err != nil {
		log.Printf("Failed to save match %s: %v", req.ID, err)
		http.Error(w, "Failed to save match", http.StatusInternalServerError)
		return
	}

	session := &Session{
		ID:        req.ID,
		Game:      req.Game,
		PlayerIDs: [2]string{req.Players[0], req.Players[1]},
	}
	m.session[session.ID] = session

	if changed := m.sessionChanged[session.ID]; changed != nil {
		delete(m.sessionChanged, session.ID)
		close(changed)
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	if err := json.NewEncoder(w).Encode(map[string]string{
		"sessionId": session.ID,
		"status":    "created",
	}); err != nil {
		log.Printf("Failed to encode match response for %s: %v", session.ID, err)
	}
}

// matchServerAddress returns the address saved in the match document: the one
// from the matchmaker, or else SPILLSERVER_IP with the port added if missing.
func matchServerAddress(requested string) string {
	if requested = strings.TrimSpace(requested); requested != "" {
		return requested
	}

	address := strings.TrimSpace(os.Getenv(consts.AddressFromEnv))
	if address == "" {
		return ""
	}
	if _, _, err := net.SplitHostPort(address); err == nil {
		return address
	}

	port := strings.TrimSpace(os.Getenv(consts.PortFromEnv))
	if port == "" {
		port = consts.DefaultPort
	}
	return net.JoinHostPort(address, port)
}

// finishMatch marks the matchlogg document as finished. CouchDB needs the
// current _rev, so read first, then write; retry once if someone else
// updated the document in between. Read as a map so no fields are lost.
func (m *Manager) finishMatch(
	ctx context.Context,
	matchID string,
	result elo.MatchResult,
) error {
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		var doc map[string]interface{}
		if err := m.Matches.Get(ctx, matchID).ScanDoc(&doc); err != nil {
			return fmt.Errorf("read match %s: %w", matchID, err)
		}

		doc["status"] = "finished"
		doc["winner"] = result.Winner

		doc["player1OldElo"] = result.Player1OldElo
		doc["player1NewElo"] = result.Player1NewElo
		doc["player2OldElo"] = result.Player2OldElo
		doc["player2NewElo"] = result.Player2NewElo

		if _, err := m.Matches.Put(ctx, matchID, doc); err == nil {
			return nil
		} else if kivik.HTTPStatus(err) != http.StatusConflict {
			return fmt.Errorf("update match %s: %w", matchID, err)
		} else {
			lastErr = err
		}
	}
	return fmt.Errorf("update match %s: %w", matchID, lastErr)
}

// closeSession removes the match from memory, tells both players the game
// is over and closes their connections. It must NOT hold m.mu while closing:
// cleanup() -> removeClient() takes the lock itself.
func (m *Manager) closeSession(session *Session, winner string) {
	m.mu.Lock()
	delete(m.session, session.ID)
	var players []*Client
	for _, p := range session.Players {
		if p != nil && m.clients[p] {
			players = append(players, p)
		}
	}
	m.mu.Unlock()

	for _, p := range players {
		m.send(p, Message{Type: "game_over", SessionID: session.ID, PlayerID: winner})
	}

	// Give the write loop a moment to flush game_over before the socket closes.
	time.Sleep(100 * time.Millisecond)
	for _, p := range players {
		p.cleanup()
	}
}
