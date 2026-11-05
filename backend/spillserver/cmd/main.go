package main

import (
	"log"
	"net/http"
	"spillserver/internal/server"

	"github.com/joho/godotenv"
)


func main() {
	err := godotenv.Load()
	if err != nil {
		log.Println("Could not load .env:", err)
		return
	}


	server.SetupAPI()
	//for testing purposes and needs to be changed to correct port later
    log.Println("server listening at http://localhost:8080")
	log.Fatal(http.ListenAndServe(":8080", nil))
	
}

