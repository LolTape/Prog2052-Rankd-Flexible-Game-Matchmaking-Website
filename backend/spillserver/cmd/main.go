package main

import (
	"log"
	"net/http"
	"spillserver/internal/server"
)


func main() {
	server.SetupAPI()
	//for testing purposes and needs to be changed to correct port later
    log.Println("server listening at http://localhost:8080")
	log.Fatal(http.ListenAndServe(":8080", nil))
	
}

