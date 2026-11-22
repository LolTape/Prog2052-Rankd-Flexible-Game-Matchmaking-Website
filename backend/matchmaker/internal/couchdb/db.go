package couchdb

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strings"

	"matchmaker/internal/consts"
	"matchmaker/internal/servers"

	kivik "github.com/go-kivik/kivik/v4"
	_ "github.com/go-kivik/kivik/v4/couchdb" // The CouchDB driver
	"github.com/joho/godotenv"
)

func Connect() (*kivik.Client, error) {
	if err := godotenv.Load(); err != nil {
		return nil, fmt.Errorf("failed to load .env: %w", err)
	}

	couchURL := os.Getenv("COUCHDB_URL")
	couchUser := os.Getenv("COUCHDB_USER")
	couchPassword := os.Getenv("COUCHDB_PASSWORD")

	client, err := kivik.New(
		"couch",
		fmt.Sprintf("http://%s:%s@%s:5984/", couchUser, couchPassword, couchURL),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create CouchDB client: %w", err)
	}

	return client, nil
}

// GetServers reads config/servers, the same document the router uses.
func GetServers(ctx context.Context, db *kivik.DB) (servers.Config, error) {
	var cfg servers.Config

	if err := db.Get(ctx, consts.ServersDoc).ScanDoc(&cfg); err != nil {
		return servers.Config{}, fmt.Errorf("read %s/%s: %w", consts.ConfigDB, consts.ServersDoc, err)
	}

	return cfg, nil
}

func GameExists(ctx context.Context, db *kivik.DB, id string) (bool, error) {
	var game struct{}

	err := db.Get(ctx, id).ScanDoc(&game)
	if err == nil {
		return true, nil
	}
	if kivik.HTTPStatus(err) == http.StatusNotFound {
		return false, nil
	}

	return false, fmt.Errorf("look up game %q: %w", id, err)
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

		// Design documents are not games
		if strings.HasPrefix(id, "_design/") {
			continue
		}

		games = append(games, id)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return games, nil
}
