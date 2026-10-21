package server

import (
	"log"
	"main/couchdb"
	"main/matchmaker/internal/consts"
	"main/matchmaker/internal/handler"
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

	router.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		handler.HandleRequests(w, r, queueHandler)
	})

	router.HandleFunc(consts.TicTacToePath, func(w http.ResponseWriter, r *http.Request) {
		wsManager.ServeWS(w, r, "tictactoe")
	})

	router.HandleFunc(consts.BattleShipPath, func(w http.ResponseWriter, r *http.Request) {
		wsManager.ServeWS(w, r, "battleship")
	})

	go queueHandler.StartMatchmakingWorker()

	log.Printf("Matchmaking server listening on port %s", port)

	if err := http.ListenAndServe(":"+port, router); err != nil {
		log.Fatal("Failed to start server: ", err)
	}
}
