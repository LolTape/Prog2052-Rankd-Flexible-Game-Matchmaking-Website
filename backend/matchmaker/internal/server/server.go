package server

import (
	"context"
	"log"
	"matchmaker/internal/consts"
	"matchmaker/internal/couchdb"
	"matchmaker/internal/handler"
	"matchmaker/internal/manager"
	"matchmaker/internal/queue"
	"matchmaker/internal/servers"
	"net/http"
)

func MainFunction(port string) {

	client, err := couchdb.Connect()
	if err != nil {
		log.Fatal("Failed to connect to CouchDB: ", err)
	}

	log.Println("Successfully connected to CouchDB")

	// Database containing users
	users := client.DB("brukere")

	// Database containing game documents.
	gamesDB := client.DB("games")

	// Database containing config/servers
	configDB := client.DB(consts.ConfigDB)

	wsManager := manager.NewManager(users)
	wsManager.Servers = servers.NewPicker(func(ctx context.Context) (servers.Config, error) {
		return couchdb.GetServers(ctx, configDB)
	})

	queueHandler := &queue.Handler{
		DB:       users,
		Notifier: wsManager,
	}

	router := http.NewServeMux()

	router.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		handler.HandleRequests(w, r, queueHandler)
	})

	// Fetch games dynamically from CouchDB
	games, err := couchdb.GetGameIDs(gamesDB)
	if err != nil {
		log.Fatal("Failed to retrieve games: ", err)
	}

	// Register a WebSocket endpoint for every game
	for _, game := range games {

		path := "/queue/" + game

		router.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			wsManager.ServeWS(w, r, game, queueHandler)
		})

		log.Printf("Registered game: %s at %s", game, path)
	}

	go queueHandler.StartMatchmakingWorker()

	log.Printf("Matchmaking server listening on port %s", port)

	if err := http.ListenAndServe(":"+port, router); err != nil {
		log.Fatal("Failed to start server: ", err)
	}
}
