package main

import (
	"log"
	"spillserver/internal/server"
	"os"
	"github.com/joho/godotenv"
	"time"
	"spillserver/internal/consts"
)


func main() {
	err := godotenv.Load()
	if err != nil {
		log.Println("Could not load .env:", err)
		return
	}

	log.Println("Starting server, current time: ", consts.StartTime)

	port := os.Getenv(consts.PortFromEnv)
	if port == "" {
		log.Println("$PORT has not been set. Default:", consts.DefaultPort)
		port = consts.DefaultPort
	} else {
		log.Println("$PORT has been set: ", port)
	}

	server.MainFunction(port)
	
	log.Println("Server stopped, current time: ", time.Now())
	log.Println("Total server uptime from start to stop in seconds: ", time.Since(consts.StartTime).Seconds())
	
}

