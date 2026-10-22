package websocket

import (
	"encoding/json"
	"log"
	"net/http"
	"strings"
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

	doc := MatchDocument{
		ID:      req.ID,
		Game:    req.Game,
		Players: req.Players,
		Status:  "active",
		Server:  "192.168.0.10",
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
