// Package couchtest is a tiny in-memory stand-in for CouchDB, for use in tests.
//
// It speaks just enough of the CouchDB HTTP API for the router: reading a
// document (GET /db/id) and deleting one (DELETE /db/id?rev=...). Tests point a
// kivik client at URL() and get real HTTP round trips without a database.
package couchtest

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
)

// Rev is the revision given to every document stored with Put.
const Rev = "1-abc"

// Fake is an in-memory CouchDB. Create one with New.
type Fake struct {
	srv *httptest.Server

	mu   sync.Mutex
	docs map[string]map[string]any // "db/id" -> document
	hits map[string]int            // "METHOD db/id" -> number of requests
	down bool
}

// New starts a fake CouchDB that is shut down when the test ends.
func New(t testing.TB) *Fake {
	t.Helper()
	f := &Fake{docs: map[string]map[string]any{}, hits: map[string]int{}}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

// URL is the data source name to hand to kivik.New("couch", ...).
func (f *Fake) URL() string { return f.srv.URL }

// Put stores doc as db/id, replacing any earlier version. _id and _rev are
// filled in, so the caller only supplies the document's own fields.
func (f *Fake) Put(db, id string, doc map[string]any) {
	stored := map[string]any{"_id": id, "_rev": Rev}
	for k, v := range doc {
		stored[k] = v
	}
	f.mu.Lock()
	f.docs[db+"/"+id] = stored
	f.mu.Unlock()
}

// Remove deletes db/id without going through HTTP.
func (f *Fake) Remove(db, id string) {
	f.mu.Lock()
	delete(f.docs, db+"/"+id)
	f.mu.Unlock()
}

// Has reports whether db/id currently exists.
func (f *Fake) Has(db, id string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ok := f.docs[db+"/"+id]
	return ok
}

// Hits is how many requests with this method the fake has received for db/id.
func (f *Fake) Hits(method, db, id string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.hits[method+" "+db+"/"+id]
}

// SetDown makes every request fail with a 500, as if CouchDB were broken.
func (f *Fake) SetDown(down bool) {
	f.mu.Lock()
	f.down = down
	f.mu.Unlock()
}

func (f *Fake) serve(w http.ResponseWriter, r *http.Request) {
	db, id, ok := strings.Cut(strings.Trim(r.URL.Path, "/"), "/")
	if unescaped, err := url.PathUnescape(id); err == nil {
		id = unescaped
	}
	key := db + "/" + id

	f.mu.Lock()
	defer f.mu.Unlock()
	f.hits[r.Method+" "+key]++

	if f.down {
		reply(w, http.StatusInternalServerError, map[string]any{"error": "internal_server_error", "reason": "fake is down"})
		return
	}
	if !ok || id == "" {
		reply(w, http.StatusBadRequest, map[string]any{"error": "bad_request", "reason": "only /db/id is supported"})
		return
	}

	doc, found := f.docs[key]
	if !found {
		reply(w, http.StatusNotFound, map[string]any{"error": "not_found", "reason": "missing"})
		return
	}
	rev, _ := doc["_rev"].(string)

	switch r.Method {
	case http.MethodGet:
		w.Header().Set("ETag", `"`+rev+`"`)
		reply(w, http.StatusOK, doc)
	case http.MethodDelete:
		if r.URL.Query().Get("rev") != rev {
			reply(w, http.StatusConflict, map[string]any{"error": "conflict", "reason": "Document update conflict."})
			return
		}
		delete(f.docs, key)
		w.Header().Set("ETag", `"2-deleted"`)
		reply(w, http.StatusOK, map[string]any{"ok": true, "id": id, "rev": "2-deleted"})
	default:
		reply(w, http.StatusMethodNotAllowed, map[string]any{"error": "method_not_allowed", "reason": r.Method})
	}
}

func reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
