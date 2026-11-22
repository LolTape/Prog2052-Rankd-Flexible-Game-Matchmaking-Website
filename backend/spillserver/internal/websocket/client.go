package websocket

import (
	"context"
	"encoding/json"
	"log"
	"spillserver/internal/elo"

	"github.com/gorilla/websocket"
)

type ClientList map[*Client]bool

func NewClient(conn *websocket.Conn, manager *Manager) *Client {
	return &Client{
		id:         newID(),
		connection: conn,
		manager:    manager,
		egress:     make(chan []byte, 32),
	}
}

func (c *Client) readMessages() {
	defer c.cleanup()
	for {

		messageType, payload, err := c.connection.ReadMessage()

		// If connection is closed
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				log.Printf("error reading message: %v", err)
			}
			break
		}

		var msg Message
		if err := json.Unmarshal(payload, &msg); err != nil {
			log.Println("invalid JSON:", err)
			continue
		}

		switch msg.Type {
		case "match_result":
			c.handleMatchResult(msg.Payload)
		default:
			c.manager.handleMessage(c, payload)
			log.Println(messageType)
			log.Println(string(payload))
		}
	}
}

// When messages are sent, we write them to egress channel, and
// these messages are one by one sent to websockets in order to avoid race conditions.
func (c *Client) writeMessages() {
	defer c.cleanup()

	for payload := range c.egress {
		if err := c.connection.WriteMessage(websocket.TextMessage, payload); err != nil {
			log.Println("Error writing message: ", err)
			return
		}
	}
}

func (c *Client) handleMatchResult(payload json.RawMessage) {
	// Only the winner is taken from the browser
	var reported struct {
		Winner string `json:"winner"`
	}

	if err := json.Unmarshal(payload, &reported); err != nil {
		log.Println("invalid match result:", err)
		return
	}

	if !elo.ValidWinner(reported.Winner) {
		log.Println("invalid winner in match result:", reported.Winner)
		return
	}

	// Claim the result only after validation so a malformed message cannot
	// leave the session permanently marked finished.
	c.manager.mu.Lock()
	if c.session == nil || c.session.Finished {
		c.manager.mu.Unlock()
		return
	}
	c.session.Finished = true
	session := c.session
	c.manager.mu.Unlock()

	// The game and the players come from the match, not from the browser
	result := elo.MatchResult{
		Type:    session.Game,
		Winner:  reported.Winner,
		Player1: session.PlayerIDs[0],
		Player2: session.PlayerIDs[1],
	}

	log.Println(result)

	updater := &elo.EloUpdater{
		Users: c.manager.Users,
	}

	change, err := updater.UpdateMatch(context.Background(), result)
	if err != nil {
		log.Println("Elo update failed:", err)
		return
	}

	result.Player1NewElo = change.Player1New
	result.Player2NewElo = change.Player2New
	result.Player1OldElo = change.Player1Old
	result.Player2OldElo = change.Player2Old

	// Mark the match finished in matchlogg
	if err := c.manager.finishMatch(context.Background(), session.ID, result); err != nil {
		log.Println("could not mark match finished:", err)
	}

	// Remove the match and both players from the server
	c.manager.closeSession(session, result.Winner)
}

// Kobler av clienten og sletter det fra manageren
func (c *Client) cleanup() {
	c.cleanupOnce.Do(func() {
		c.manager.removeClient(c)
		if c.connection != nil {
			c.connection.Close()
		}
	})
}
