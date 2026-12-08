package couchdb

import (
	"fmt"
	"log"
	"os"

	kivik "github.com/go-kivik/kivik/v4"
	_ "github.com/go-kivik/kivik/v4/couchdb" // The CouchDB driver
	"github.com/joho/godotenv"
)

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
