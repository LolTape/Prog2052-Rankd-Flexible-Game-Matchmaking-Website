package couchdb

import (
	"fmt"
	"os"

	kivik "github.com/go-kivik/kivik/v4"
	_ "github.com/go-kivik/kivik/v4/couchdb"

)

func Connect() (*kivik.Client, error) {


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