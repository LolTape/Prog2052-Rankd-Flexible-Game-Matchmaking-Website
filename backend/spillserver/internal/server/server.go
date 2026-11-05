package server

import (
	"log"
	"net/http"
	"spillserver/couchdb"
	"spillserver/internal/websocket"
)

func SetupAPI() {
	client, err := couchdb.Connect()
	if err != nil {
		log.Fatal("could not connect to CouchDB: ", err)
	}

	users := client.DB("brukere")
	matches := client.DB("matchlogg")

	websocketManager := websocket.NewManager(users, matches)

	http.HandleFunc("/play/{matchID}", websocketManager.ServeWS)
	http.HandleFunc("/match", websocketManager.CreateMatch)
}