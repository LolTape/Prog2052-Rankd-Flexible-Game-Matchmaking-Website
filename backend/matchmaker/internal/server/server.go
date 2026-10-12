package server

import (
	"log"
	"main/couchdb"
	"net/http"

	"github.com/joho/godotenv"
)

func MainFunction(port string) {
	// Load environment variables from .env
	err := godotenv.Load("../.env")
	if err != nil {
		log.Fatal("Error loading .env file: ", err)
	}

	// Connect to CouchDB
	client, err := couchdb.Connect()
	if err != nil {
		log.Fatal("Failed to connect to CouchDB: ", err)
	}

	log.Println("Successfully connected to CouchDB")

	// Select the users database
	users := client.DB("brukere")
	_ = users // Use the users database as needed

	// Create HTTP router
	router := http.NewServeMux()

	// Example route
	router.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("Server is running!"))
	})

	// Start HTTP server
	log.Printf("Server listening on port %s", port)

	err = http.ListenAndServe(":"+port, router)
	if err != nil {
		log.Fatal("Failed to start server: ", err)
	}

}
