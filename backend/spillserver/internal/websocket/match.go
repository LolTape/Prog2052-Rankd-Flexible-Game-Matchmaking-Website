package websocket

import (
	"encoding/json"
	"net/http"
	"log"
)



func (m *Manager) CreateMatch(w http.ResponseWriter, r * http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return 
	}

	var req CreateMatchRequest

	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		http.Error(w, "Invalid JSON body", http.StatusBadRequest)
		return
	}

	if req.ID == "" || req.Game == "" || len(req.Players) != 2  {
		http.Error(w, "Invalid match data", http.StatusBadRequest)
		return
	}

	    m.mu.Lock()
    defer m.mu.Unlock()

    if _, exists := m.session[req.ID]; exists {
        http.Error(w, "Match already exists", http.StatusConflict)
        return
    }

    player1 := m.players[req.Players[0]]
    player2 := m.players[req.Players[1]]

    // Both players must have connected and registered their usernames.
    if player1 == nil || player2 == nil ||
        !m.clients[player1] || !m.clients[player2] {
        http.Error(
            w,
            "One or both players are not connected",
            http.StatusConflict,
        )
        return
    }

    // A player can only be in one active session at a time.
    if player1.session != nil || player2.session != nil {
        http.Error(
            w,
            "One or both players are already in a match",
            http.StatusConflict,
        )
        return
    }

    // Save the match in CouchDB.
    doc := MatchDocument{
        ID:        req.ID,
        Game:      req.Game,
        Players:   []string{player1.username, player2.username},
        Status:    "active",
        Server:    "192.168.0.10",
    }

    if m.Matches == nil {
        http.Error(
            w,
            "Match database is not configured",
            http.StatusInternalServerError,
        )
        return
    }

    if _, err := m.Matches.Put(r.Context(), req.ID, doc); err != nil {
        log.Printf("Failed to save match %s: %v", req.ID, err)
        http.Error(
            w,
            "Failed to save match",
            http.StatusInternalServerError,
        )
        return
    }

    // Create the in-memory session used by your existing relay function.
    session := &Session{
        ID:      req.ID,
        Game:    req.Game,
        Players: [2]*Client{player1, player2},
    }

    m.session[session.ID] = session

    player1.session = session
    player1.playerIndex = 0

    player2.session = session
    player2.playerIndex = 1

    // Notify both clients that the match is ready.
    for index, player := range session.Players {
        m.send(player, Message{
            Type:        "session.ready",
            SessionID:   session.ID,
            PlayerID:    player.id,
            PlayerIndex: index,
            Game:        session.Game,
        })
    }

    w.Header().Set("Content-Type", "application/json")
    w.WriteHeader(http.StatusCreated)

    _ = json.NewEncoder(w).Encode(map[string]string{
        "sessionId": session.ID,
        "status":    "created",
    })
}