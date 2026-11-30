package main

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
	"os"
	"strings"

	kivik "github.com/go-kivik/kivik/v4"
)

// stored is what the script reads of a document it may delete.
type stored struct {
	ID       string `json:"_id"`
	Rev      string `json:"_rev"`
	Username string `json:"username"` // only in sessions
}

// clearDatabase deletes every document in a database, not only of the test users.
// There is no way to get them back, so it asks first unless yes is set.
// Do not clear matchlogg while matches are being played: the game server
// reads the document again when a match ends, and the router uses it to find
// the game server of the match.
func clearDatabase(ctx context.Context, client *kivik.Client, name string, yes bool) error {
	db := client.DB(name)

	docs, err := documents(ctx, db)
	if err != nil {
		return fmt.Errorf("read %s: %w", name, err)
	}
	if len(docs) == 0 {
		fmt.Printf("%s is empty already\n", name)
		return nil
	}

	if !yes {
		fmt.Printf("Delete all %d documents in %s on %s? Type yes to continue: ",
			len(docs), name, os.Getenv(couchURLEnv))
		if !saidYes() {
			return fmt.Errorf("nothing deleted from %s, the answer was not yes (use -yes to skip the question)", name)
		}
	}

	deleted := 0
	for _, doc := range docs {
		gone, err := remove(ctx, db, doc.ID, doc.Rev)
		if err != nil {
			return fmt.Errorf("stopped after %d documents, at %s: %w", deleted, doc.ID, err)
		}
		if gone {
			deleted++
		}
	}

	fmt.Printf("%d documents deleted from %s\n", deleted, name)
	return nil
}

// documents returns every document in a database, except the design
// documents, they hold the indexes and the views for the databaase.
func documents(ctx context.Context, db *kivik.DB) ([]stored, error) {
	rows := db.AllDocs(ctx, kivik.IncludeDocs())
	defer rows.Close()

	var docs []stored
	for rows.Next() {
		var doc stored
		if err := rows.ScanDoc(&doc); err != nil {
			return nil, err
		}

		if strings.HasPrefix(doc.ID, "_design/") {
			continue
		}

		docs = append(docs, doc)
	}

	return docs, rows.Err()
}

// remove deletes one document and reports whether it did. A document that is
// gone already is fine. If a server saved the document after rev was read
// (409), the new revision is read and it is tried once more.
func remove(ctx context.Context, db *kivik.DB, id, rev string) (bool, error) {
	for attempt := 1; ; attempt++ {
		_, err := db.Delete(ctx, id, rev)
		if err == nil {
			return true, nil
		}
		if kivik.HTTPStatus(err) == http.StatusNotFound {
			return false, nil
		}
		if kivik.HTTPStatus(err) != http.StatusConflict || attempt == 2 {
			return false, err
		}

		var current stored
		if err := db.Get(ctx, id).ScanDoc(&current); err != nil {
			if kivik.HTTPStatus(err) == http.StatusNotFound {
				return false, nil
			}
			return false, err
		}
		rev = current.Rev
	}
}

// saidYes reads one line from the terminal. Everything but y or yes is a no,
// also when there is no terminal to answer in.
func saidYes() bool {
	answer, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	answer = strings.ToLower(strings.TrimSpace(answer))
	return answer == "y" || answer == "yes"
}
