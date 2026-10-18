package manager

import (
	"log"

	"github.com/gorilla/websocket"
)

// NewClient creates a client for an established WebSocket connection.
func NewClient(conn *websocket.Conn, manager *Manager) *Client {
	return &Client{
		id:      newID(),
		conn:    conn,
		manager: manager,
		egress:  make(chan []byte, 256),
	}
}

// readMessages continuously reads messages from the client.
func (c *Client) readMessages() {
	defer c.disconnect()

	for {
		_, message, err := c.conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(
				err,
				websocket.CloseGoingAway,
				websocket.CloseAbnormalClosure,
			) {
				log.Println("WebSocket read error:", err)
			}
			return
		}

		c.manager.handleMessage(c, message)
	}
}

// writeMessages is the only goroutine that writes normal messages
// to this WebSocket connection.
func (c *Client) writeMessages() {
	defer c.disconnect()

	for {
		message, ok := <-c.egress
		if !ok {
			return
		}

		if err := c.conn.WriteMessage(
			websocket.TextMessage,
			message,
		); err != nil {
			log.Println("WebSocket write error:", err)
			return
		}

		if c.closeAfterSend {
			_ = c.conn.WriteMessage(
				websocket.CloseMessage,
				websocket.FormatCloseMessage(
					websocket.CloseNormalClosure,
					"Match found",
				),
			)
			return
		}
	}
}

// disconnect safely initiates cleanup once, even if both loops exit.
func (c *Client) disconnect() {
	c.closeOnce.Do(func() {
		// Remove the client from the manager before closing egress,
		// so normal manager operations cannot enqueue more messages.
		c.manager.removeClient(c)

		close(c.egress)
		_ = c.conn.Close()
	})
}
