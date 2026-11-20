package couchdb

import (
	"context"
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

func GetGameIDs(db *kivik.DB) ([]string, error) {
	rows := db.AllDocs(context.Background())
	defer rows.Close()

	var games []string

	for rows.Next() {
		id, err := rows.ID()
		if err != nil {
			return nil, err
		}

		games = append(games, id)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return games, nil
}
