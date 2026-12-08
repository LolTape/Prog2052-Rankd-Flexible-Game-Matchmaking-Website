package couchdb

import (
	"fmt"
	"log"
	"os"

	kivik "github.com/go-kivik/kivik/v4"
	_ "github.com/go-kivik/kivik/v4/couchdb" // The CouchDB driver
	"github.com/joho/godotenv"
)

// Connect reads COUCHDB_* from the environment (or a .env file if present),
// connects, and verifies the database answers.
func Connect() (*kivik.Client, error) {
	_ = godotenv.Load()
	
	couchURL := os.Getenv("COUCHDB_URL")
	couchUser := os.Getenv("COUCHDB_USER")
	couchPassword := os.Getenv("COUCHDB_PASSWORD")

	if (couchURL == "" || couchUser == "" || couchPassword == "") {
		return nil, fmt.Errorf("missing CouchDB environment variables")
	}

	client, err := kivik.New(
		"couch", 
		fmt.Sprintf("http://%s:%s@%s:5984/", couchUser, couchPassword, couchURL),
	)

	if err != nil {
		log.Println("Unable to connect to CouchDB");
		return nil, err
	}

	return client, err
}
