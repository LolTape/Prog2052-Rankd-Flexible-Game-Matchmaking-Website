package main

import (
	"log"
	"net/http"
	"spillserver/internal"
)


func main() {
	setupAPI()

	log.Fatal(http.ListenAndServe(":8080", nil))
}

func setupAPI() {

	websocket_manager := internal.NewManager()
	http.Handle("/", http.FileServer(http.Dir("../../frontend")))
	http.HandleFunc("/ws", websocket_manager.ServeWS)
}