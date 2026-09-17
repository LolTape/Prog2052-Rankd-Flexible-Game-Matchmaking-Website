package couchdb

import (
	"fmt"
	"os"

	kivik "github.com/go-kivik/kivik/v4"
	_ "github.com/go-kivik/kivik/v4/couchdb" // The CouchDB driver
	"github.com/joho/godotenv"
)

func Connect() (*kivik.Client, error) {
	err := godotenv.Load()
    if err != nil {
        panic(err)
    }
	// Skal brukes environment variabler når vi skal faktisk bruke dette.
	// client, err := kivik.New("couch", "http://admin:rankd@localhost:5984/")
	couchURL := os.Getenv("COUCHDB_URL")
	couchUser := os.Getenv("COUCHDB_USER")
	couchPassword := os.Getenv("COUCHDB_PASSWORD")

	client, err := kivik.New(
		"couch", 
		fmt.Sprintf("http://%s:%s@%s:5984/", couchUser, couchPassword, couchURL),
	)

	if err != nil {
		panic(err)
	}

	return client, err
}
