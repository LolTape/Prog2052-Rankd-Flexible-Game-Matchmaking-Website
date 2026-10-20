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

	websocketManager := websocket.NewManager(users)

	http.HandleFunc("/play/{matchId}", websocketManager.ServeWS)
	http.Handle("/", http.FileServer(http.Dir("../../frontend")))
}