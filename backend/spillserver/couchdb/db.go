package couchdb

import (
	"fmt"
	"os"

	kivik "github.com/go-kivik/kivik/v4"
	_ "github.com/go-kivik/kivik/v4/couchdb"

	"github.com/joho/godotenv"
)

func Connect() (*kivik.Client, error) {
	err := godotenv.Load()
	if err != nil {
		return nil, err
	}

	couchURL := os.Getenv("COUCHDB_URL")
	couchUser := os.Getenv("COUCHDB_USER")
	couchPassword := os.Getenv("COUCHDB_PASSWORD")

	return kivik.New(
		"couch",
		fmt.Sprintf(
			"http://%s:%s@%s:5984/",
			couchUser,
			couchPassword,
			couchURL,
		),
	)
}