package server

import (
	"log"
	"net/http"
	"router/internal/authentication"
	"router/internal/consts"
	"router/internal/pageServer"
)

func MainFunction(port string) {

	// Instantiate new router
	router := http.NewServeMux()

	// Set up and attach handler endpoints to router, without auth check
	router.HandleFunc(consts.LOGIN_PATH, pageServer.LoginHandler)
	router.HandleFunc(consts.REGISTER_PATH, pageServer.RegisterHandler)

	// Set up and attach handler endpoints to router

	// Set up and attach file server
	fileServer := http.FileServer(http.Dir("site"))
	router.HandleFunc(consts.DEFAULT_PATH, authentication.AuthCheck(fileServer.ServeHTTP))

	// Start server
	log.Println("Starting server on port " + port + " ...")
	listenErr := http.ListenAndServe(":"+port, router)
	log.Println("Error on http listening! ", listenErr)

}
