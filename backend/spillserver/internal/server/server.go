package server

import (
	"log"
	"net/http"
	"spillserver/internal/couchdb"
	"spillserver/internal/consts"
	"spillserver/internal/websocket"
)

func MainFunction(port string) {
	client, err := couchdb.Connect()
	if err != nil {
		log.Fatal("could not connect to CouchDB: ", err)
	}

	users := client.DB("brukere")
	matches := client.DB("matchlogg")

	websocketManager := websocket.NewManager(users, matches)

	http.HandleFunc(consts.PLAY_PATH, websocketManager.ServeWS)
	http.HandleFunc(consts.MATCH_PATH, websocketManager.CreateMatch)

	log.Println("Starting server on port " + port + " ...")
	listenErr := http.ListenAndServe(":"+port, nil)
	log.Println("Error on http listening! ", listenErr)
}