package server

import (
	"context"
	"log"
	"logic/internal/auth"
	"logic/internal/consts"
	"logic/internal/couchdb"
	"logic/internal/games"
	"logic/internal/stats"
	"net/http"

	"github.com/joho/godotenv"
)

func MainFunction(port string) {
	_ = godotenv.Load()
	
	// Connect to CouchDB
	client, err := couchdb.Connect()
	if err != nil {
		log.Println("Unable to connect to CouchDB");
		return
	}

	log.Println("Successfully connected to CouchDB")

	// Keep the client available for the rest of your application
	_ = client

	users := client.DB("brukere")
	sessions := client.DB("sessions")
	matchlogg := client.DB("matchlogg")
	statistikk := client.DB("statistikk")

	gamesDB := client.DB(consts.GamesDB)

	authHandler := &auth.Handler{
		Db:       users,
		Sessions: sessions,
		Matches:  statistikk,
		Games:    gamesDB,
	}

	statsHandler := &stats.Handler{
		Db:         users,
		Sessions:   sessions,
		Auth:       *authHandler,
		Matchlogg:  matchlogg,
		Statistikk: statistikk,
	}

	gamesHandler := &games.Handler{
		Db: gamesDB,
	}

	// Deletes expired sessionTokens
	go authHandler.StartSessionCleanup(context.Background())

	// Moves finished matches from matchlogg to statistikk database
	go statsHandler.StartArchiveMatch(context.Background())

	router := http.NewServeMux()

	router.HandleFunc(consts.FRONTEND_LOGIN_PATH, authHandler.LoginHandler)
	router.HandleFunc(consts.LOGIN_PATH, authHandler.LoginHandler)
	router.HandleFunc(consts.LOGOUT_PATH, authHandler.LogoutHandler)
	router.HandleFunc(consts.ME_PATH, authHandler.MeHandler)
	router.HandleFunc(consts.REGISTER_PATH, authHandler.RegisterHandler)
	router.HandleFunc(consts.PASSWORD_PATH, authHandler.ChangePasswordHandler)
	router.HandleFunc(consts.ACCOUNT_PATH, authHandler.DeleteAccountHandler)
	router.HandleFunc(consts.STATS_PATH, statsHandler.UserStats)
	router.HandleFunc(consts.GAMES_PATH, gamesHandler.GamesHandler)

	log.Println("Starting server on port " + port + " ...")
	listenErr := http.ListenAndServe(":"+port, router)
	log.Println("Error on http listening! ", listenErr)

}
