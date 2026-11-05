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
	if err := godotenv.Load(); err != nil {
		log.Println("no .env file found; using container environment variables")
	}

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
