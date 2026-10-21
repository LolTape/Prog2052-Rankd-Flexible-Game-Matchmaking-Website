package server

import (
	"context"
	"log"
	"net/http"
	"time"

	"router/internal/authentication"
	"router/internal/consts"
	"router/internal/couchdb"
)

// Router holds everything the handlers need.
type Router struct {
	proxy *Proxy
	store *couchdb.Store
	auth  *authentication.Auth
}

func MainFunction(port string) {
	// Fail at startup, not on the first request, if CouchDB is unreachable.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	store, err := couchdb.Connect(ctx)
	cancel()
	if err != nil {
		log.Fatal("CouchDB: ", err)
	}
	log.Println("Successfully connected to CouchDB")

	auth := authentication.New(store)
	rt := &Router{proxy: NewProxy(), store: store, auth: auth}

	mux := http.NewServeMux()
	fileServer := http.FileServer(http.Dir("site"))

	// Health endpoit for haproxy to check against
	mux.HandleFunc("GET "+consts.HEALTH_PATH, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	})

	// Login and register go straight to the business logic server, which
	// creates the session and sets the cookie. Here we don't have to auth
	mux.HandleFunc("POST "+consts.LOGIN_PATH, rt.api)
	mux.HandleFunc("POST "+consts.REGISTER_PATH, rt.api)

	// The login page and the static assets it needs so this can be accessed without logging inn
	for _, p := range consts.PublicStaticPaths {
		mux.Handle(p, fileServer)
	}

	// Authenticated endpoints
	mux.HandleFunc(consts.API_PATH, auth.Check(rt.api))                   // /api/me, /api/logout, ...
	mux.HandleFunc(consts.QUEUE_PATH, auth.Check(rt.queue))               // WebSocket to the matchmaker
	mux.HandleFunc(consts.PLAY_PATH, auth.Check(rt.play))                 // WebSocket to the spillserver
	mux.HandleFunc(consts.DEFAULT_PATH, auth.Check(fileServer.ServeHTTP)) // all other html,... pages

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           logging(mux),
		ReadHeaderTimeout: 10 * time.Second,
		// No WriteTimeout / ReadTimeout / IdleTimeout: they would cut WebSockets.
	}

	log.Println("Starting server on port " + port + " ...")
	log.Println("Server stopped: ", srv.ListenAndServe())
}

// logging prints one line per request. For a WebSocket the line appears when
// the connection closes, with the full duration.
func logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start).Round(time.Millisecond))
	})
}
