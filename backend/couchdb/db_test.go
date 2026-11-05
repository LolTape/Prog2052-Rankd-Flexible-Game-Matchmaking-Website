package couchdb

import (
	"context"
	"testing"

	"github.com/joho/godotenv"
)

func TestCouchDBConnectionAndDocumentLifecycle(t *testing.T) {

	err := godotenv.Load("../.env")
	if err != nil {
		t.Fatalf("failed to load .env: %v", err)
	}
	// Connect to CouchDB
	client, err := Connect()
	if err != nil {
		t.Fatalf("failed to connect to CouchDB: %v", err)
	}

	// Select the database
	db := client.DB("rankd")

	ctx := context.Background()

	// Test document
	docID := "test-document"

	doc := map[string]interface{}{
		"_id":     docID,
		"test":    true,
		"message": "This document is only for testing",
	}

	// Create document
	rev, err := db.Put(ctx, docID, doc)
	if err != nil {
		t.Fatalf("failed to create document: %v", err)
	}

	t.Logf("document created with revision: %s", rev)

	// Make sure the document exists
	var result map[string]interface{}

	err = db.Get(ctx, docID).ScanDoc(&result)
	if err != nil {
		t.Fatalf("failed to retrieve created document: %v", err)
	}

	if result["_id"] != docID {
		t.Fatalf(
			"expected document ID %q, got %v",
			docID,
			result["_id"],
		)
	}

	t.Log("document successfully retrieved")

	// Delete document
	deleteRev, err := db.Delete(ctx, docID, rev)
	if err != nil {
		t.Fatalf("failed to delete document: %v", err)
	}

	t.Logf("document deleted with revision: %s", deleteRev)

	// Verify document was deleted
	err = db.Get(ctx, docID).ScanDoc(&result)
	if err == nil {
		t.Fatalf("expected document to be deleted, but it still exists")
	}

	t.Log("document successfully deleted")
}
