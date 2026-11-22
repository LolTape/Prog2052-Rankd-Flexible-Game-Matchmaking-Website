package server

import (
	"context"
	"log"
	"matchmaker/internal/consts"
	"matchmaker/internal/couchdb"
	"matchmaker/internal/games"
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

	// Games added later are looked up when a player queues for them
	gameIDs, err := couchdb.GetGameIDs(gamesDB)
	if err != nil {
		log.Fatal("Failed to retrieve games: ", err)
	}

	registry := games.NewRegistry(func(ctx context.Context, game string) (bool, error) {
		ctx, cancel := context.WithTimeout(ctx, consts.ServerListTimeout)
		defer cancel()
		return couchdb.GameExists(ctx, gamesDB, game)
	})
	registry.Add(gameIDs...)

	for _, game := range registry.Known() {
		log.Printf("Registered game: %s at /queue/%s", game, game)
	}

	// WebSocket endpoint for every game
	router.HandleFunc(consts.GAME_QUEUE_PATH, handler.GameQueue(
		registry,
		func(w http.ResponseWriter, r *http.Request, game string) {
			wsManager.ServeWS(w, r, game, queueHandler)
		},
		func(w http.ResponseWriter, r *http.Request) {
			handler.HandleRequests(w, r, queueHandler)
		},
	))

	go queueHandler.StartMatchmakingWorker()

	log.Printf("Matchmaking server listening on port %s", port)

	if err := http.ListenAndServe(":"+port, router); err != nil {
		log.Fatal("Failed to start server: ", err)
	}
}
