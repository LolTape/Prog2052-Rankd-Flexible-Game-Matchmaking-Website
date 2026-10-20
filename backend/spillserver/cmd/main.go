package main

import (
	"log"
	"net/http"
	"spillserver/internal"
	"spillserver/couchdb"
)


func main() {
	setupAPI()
	//for testing purposes and needs to be changed to correct port later
    log.Println("server listening at http://localhost:8080")
	log.Fatal(http.ListenAndServe(":8080", nil))
	
}

func setupAPI() {
	client, err := couchdb.Connect()
	if err != nil {
		log.Fatal("could not connect to CouchDB: ", err)
	}

	users := client.DB("brukere")

	websocketManager := internal.NewManager(users)

	http.HandleFunc("/ws", websocketManager.ServeWS)
	http.Handle("/", http.FileServer(http.Dir("../../frontend")))
}