package server

import (
	"context"
	"log"
	"logic/internal/auth"
	"logic/internal/consts"
	"logic/internal/couchdb"
	"logic/internal/frontpage"
	"logic/internal/games"
	"logic/internal/stats"
	"net/http"

	"github.com/joho/godotenv"
)

func MainFunction(port string) {
	err := godotenv.Load()
	if err != nil {
		panic(err)
	}

	// Connect to CouchDB
	client, err := couchdb.Connect()
	if err != nil {
		panic(err)
	}

	log.Println("Successfully connected to CouchDB")

	// Keep the client available for the rest of your application
	_ = client

	users := client.DB("brukere")
	sessions := client.DB("sessions")
	matchlogg := client.DB("matchlogg")

	authHandler := &auth.Handler{
		Db:       users,
		Sessions: sessions,
	}

	frontPageHandler := frontpage.Handler{
		Db:       users,
		Sessions: sessions,
		Auth:     *authHandler,
	}

	statsHandler := &stats.Handler{
		Db:        users,
		Sessions:  sessions,
		Auth:      *authHandler,
		Matchlogg: matchlogg,
	}

	gamesHandler := &games.Handler{
		Db: client.DB(consts.GamesDB),
	}

	// Sletter expired sessionTokens
	go authHandler.StartSessionCleanup(context.Background())

	router := http.NewServeMux()

	router.HandleFunc(consts.DEFAULT_PATH, frontPageHandler.FrontPageHandler)
	router.HandleFunc(consts.FRONTEND_LOGIN_PATH, authHandler.LoginHandler)
	router.HandleFunc(consts.LOGIN_PATH, authHandler.LoginHandler)
	router.HandleFunc(consts.LOGOUT_PATH, authHandler.LogoutHandler)
	router.HandleFunc(consts.ME_PATH, authHandler.MeHandler)
	router.HandleFunc(consts.REGISTER_PATH, authHandler.RegisterHandler)
	router.HandleFunc(consts.STATS_PATH, statsHandler.UserStats)

	// Setter de ulike directories slik at programmet kan finne fram de ressursene
	// som trengs for å designe frontend
	router.Handle("/css/",
		http.StripPrefix("/css/",
			http.FileServer(http.Dir("../frontend/css")),
		),
	)

	router.Handle("/js/",
		http.StripPrefix("/js/",
			http.FileServer(http.Dir("../frontend/js")),
		),
	)

	router.Handle("/assets/",
		http.StripPrefix("/assets/",
			http.FileServer(http.Dir("../frontend/assets")),
		),
	)

	router.Handle("/frontend/",
		http.StripPrefix("/frontend/",
			http.FileServer(http.Dir("../frontend")),
		),
	)
	router.HandleFunc(consts.GAMES_PATH, gamesHandler.GamesHandler)

	log.Println("Starting server on port " + port + " ...")
	listenErr := http.ListenAndServe(":"+port, router)
	log.Println("Error on http listening! ", listenErr)

}
