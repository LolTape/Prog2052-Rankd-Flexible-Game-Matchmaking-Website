package couchdb

import (
	"fmt"
	"os"

	kivik "github.com/go-kivik/kivik/v4"
	_ "github.com/go-kivik/kivik/v4/couchdb"
	"github.com/joho/godotenv"
)

// Connect reads COUCHDB_* from the environment (or a .env file if present)
func Connect() (*kivik.Client, error) {
	_ = godotenv.Load()

	couchURL := os.Getenv("COUCHDB_URL")
	couchUser := os.Getenv("COUCHDB_USER")
	couchPassword := os.Getenv("COUCHDB_PASSWORD")

	if (couchURL == "" || couchUser == "" || couchPassword == "") {
		return nil, fmt.Errorf("missing CouchDB environment variables")
	}
	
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