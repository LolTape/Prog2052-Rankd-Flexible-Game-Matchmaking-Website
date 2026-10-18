package server

import (
	"encoding/json"
	"log"
	"main/couchdb"
	"main/matchmaker/internal/consts"
	"main/matchmaker/internal/manager"
	"main/matchmaker/internal/queue"
	"net/http"

	"github.com/joho/godotenv"
)

func MainFunction(port string) {
	if err := godotenv.Load("../.env"); err != nil {
		log.Fatal("Error loading .env file: ", err)
	}

	client, err := couchdb.Connect()
	if err != nil {
		log.Fatal("Failed to connect to CouchDB: ", err)
	}

	log.Println("Successfully connected to CouchDB")

	users := client.DB("brukere")
	wsManager := manager.NewManager(users)

	queueHandler := &queue.Handler{
		DB:       users,
		Notifier: wsManager,
	}

	router := http.NewServeMux()

	router.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		wsManager.ServeWS(w, r)
	})

	router.HandleFunc(consts.DEFAULT_PATH, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("Matchmaking server is running!"))
	})

	router.HandleFunc(
		"POST "+consts.JOIN_QUEUE_PATH,
		queueHandler.JoinQueue,
	)

	router.HandleFunc(
		"GET "+consts.GET_QUEUE_PATH,
		func(w http.ResponseWriter, r *http.Request) {
			queue := queueHandler.GetQueue()

			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(queue)
		},
	)

	router.HandleFunc(
		"GET "+consts.GET_MATCH_PATH,
		func(w http.ResponseWriter, r *http.Request) {
			matches := queueHandler.GetMatch()

			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(matches)
		},
	)

	router.HandleFunc(
		"DELETE "+consts.REMOVE_FROM_QUEUE_PATH,
		func(w http.ResponseWriter, r *http.Request) {
			playerID := r.URL.Query().Get("player_id")
			if playerID == "" {
				http.Error(w, "Missing player_id parameter", http.StatusBadRequest)
				return
			}
			queueHandler.RemoveFromQueue(w, r, playerID)
		},
	)

	go queueHandler.StartMatchmakingWorker()

	log.Printf("Matchmaking server listening on port %s", port)

	if err := http.ListenAndServe(":"+port, router); err != nil {
		log.Fatal("Failed to start server: ", err)
	}
}
