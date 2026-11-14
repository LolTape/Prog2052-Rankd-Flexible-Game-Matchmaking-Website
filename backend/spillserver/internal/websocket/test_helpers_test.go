package websocket

import (
	"context"
	"testing"

	"github.com/go-kivik/kivik/v4"
	_ "github.com/go-kivik/kivik/v4/x/memorydb"
)

// newMemoryDatabase creates an isolated database without requiring a CouchDB service.
func newMemoryDatabase(t *testing.T, name string) *kivik.DB {
	t.Helper()

	client, err := kivik.New("memory", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := client.CreateDB(context.Background(), name); err != nil {
		t.Fatal(err)
	}
	return client.DB(name)
}
