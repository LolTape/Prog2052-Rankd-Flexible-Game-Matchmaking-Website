package internal

import (
	"log"
	"github.com/gorilla/websocket"
)


type ClientList map[*Client]bool



func NewClient(conn *websocket.Conn, manager *Manager) *Client {
	return &Client{
		id: newID(),
		connection: conn,
		manager: manager,
		egress: make(chan []byte, 32),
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

		c.manager.handleMessage(c, payload)

		log.Println(messageType)
		log.Println(string(payload))
	}
}

// When messages are sent, we write them to egress channel, and 
// these messages are one by one sent to websockets in order to avoid race conditions.
func (c* Client) writeMessages() {
	defer c.cleanup()

	for payload := range c.egress {
		if err := c.connection.WriteMessage(websocket.TextMessage, payload);
		err != nil {
			log.Println("Error writing message: ", err)
			return
		}
	}
}

// Kobler av clienten og sletter det fra manageren
func (c *Client) cleanup() {
	c.cleanupOnce.Do(func() {
		c.manager.removeClient(c)
		c.connection.Close()
	})
}

