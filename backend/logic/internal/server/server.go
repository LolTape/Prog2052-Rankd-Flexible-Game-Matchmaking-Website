package server

import (
	"db/couchdb"
	"db/logic/internal/auth"
	"db/logic/internal/consts"
	"log"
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
	
	router := http.NewServeMux()

	router.HandleFunc(consts.LOGIN_PATH, authHandler.LoginHandler)
	router.HandleFunc(consts.REGISTER_PATH, authHandler.RegisterHandler)
	router.HandleFunc(consts.ME_PATH, authHandler.MeHandler)

	log.Println("Starting server on port " + port + " ...")
	listenErr := http.ListenAndServe(":"+port, router)
	log.Println("Error on http listening! ", listenErr)

}