package server

import (
	"context"
	"log"
	"main/couchdb"
	"main/logic/internal/auth"
	"main/logic/internal/consts"
	"main/logic/internal/frontpage"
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

	authHandler := &auth.Handler{
		Db: users,
		Sessions: sessions,
	}

	frontPageHandler := frontpage.Handler {
		Db: users,
		Sessions: sessions,
		Auth: *authHandler,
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

	log.Println("Starting server on port " + port + " ...")
	listenErr := http.ListenAndServe(":"+port, router)
	log.Println("Error on http listening! ", listenErr)

}