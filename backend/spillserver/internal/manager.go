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
}

func (m *Manager) ServeWS(w http.ResponseWriter, r *http.Request) {
	log.Println("new connection")

	// upgrades the regular http request into a websocket
	match_conn, err := websocketUpgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Println(err)
		return
	}

	match_conn.Close()
}