package couchdb_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"logic/internal/couchdb"
)

// TestConnectVerifiesRequiredDatabases checks the configured server and both application databases.
func TestConnectVerifiesRequiredDatabases(t *testing.T) {
	_, testFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("could not locate test file")
	}
	moduleDir := filepath.Clean(filepath.Join(filepath.Dir(testFile), "..", ".."))
	if _, err := os.Stat(filepath.Join(moduleDir, ".env")); errors.Is(err, os.ErrNotExist) {
		t.Skip("integration test requires backend/logic/.env")
	} else if err != nil {
		t.Fatalf("could not inspect backend/logic/.env: %v", err)
	}

	workingDir, err := os.Getwd()
	if err != nil {
		t.Fatalf("could not get working directory: %v", err)
	}
	// Connect loads .env relative to the working directory, so run it from the module root.
	if err := os.Chdir(moduleDir); err != nil {
		t.Fatalf("could not change to logic module directory: %v", err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(workingDir); err != nil {
			t.Errorf("could not restore working directory: %v", err)
		}
	})

	client, err := couchdb.Connect()
	if err != nil {
		t.Fatalf("could not create CouchDB client: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if _, err := client.Version(ctx); err != nil {
		t.Fatalf("could not reach CouchDB: %v", err)
	}
	
	users := "brukere"
	matchLog := "matchlogg"

	for _, name := range []string{users, matchLog} {
		exists, err := client.DBExists(ctx, name)
		if err != nil {
			t.Errorf("could not check database %q: %v", name, err)
			continue
		}
		if !exists {
			t.Errorf("required CouchDB database %q does not exist", name)
		}
	}
}
