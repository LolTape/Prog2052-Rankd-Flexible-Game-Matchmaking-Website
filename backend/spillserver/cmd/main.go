package main

import (
	"log"
	"net/http"
	"spillserver/internal"
)


func main() {
	setupAPI()
	//for testing purposes and needs to be changed to correct port later
    log.Println("server listening at http://localhost:8080")
	log.Fatal(http.ListenAndServe(":8080", nil))
}

func setupAPI() {

	websocketManager := internal.NewManager()
	http.HandleFunc("/ws", websocketManager.ServeWS)
	http.Handle("/", http.FileServer(http.Dir("../../frontend")))
}