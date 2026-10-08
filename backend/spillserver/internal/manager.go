package internal

import (
	"log"
	"net/http"
	"github.com/gorilla/websocket"
)


// The game server has a manager that is dedicated for managing websockets

//takes http request and upgrades it's conenction from http requests to websocket
var (
	websocketUpgrader = websocket.Upgrader {
		// variables for keeping packages at an ok size
		ReadBufferSize: 1024,
		WriteBufferSize: 1024,

	}
)


func NewManager() *Manager{
	return &Manager{}
	clients: make(ClientList),
}

func (m *Manager) ServeWS(w http.ResponseWriter, r *http.Request) {
	log.Println("new connection")

	// upgrades the regular http request into a websocket
	conn, err := websocketUpgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Println(err)
		return
	}
	
	client := NewClient(conn, m)
	m.addClient(client)


	// Start client processes
	go client.readMessages()

}


func (m *Manager) addClient(client *Client) {
	m.Lock()
	defer m.Unlock()

	m.clients[client] = true
}

func (m *Manager) removeClient(client *Client) {
	m.lock()
	defer m.Unlock()

	if _, ok := m.clients[client]; ok {
		client.connection.Close()
		delete(m.clients, client)
	}
}