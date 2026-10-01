package server

import (
	"log"
	"net/http"
	"router/internal/authentication"
	"router/internal/consts"
	//"router/internal/handlers"
	"time"
)

type Router struct {
	proxy *Proxy
}

func MainFunction(port string) {

	rt := &Router{proxy: NewProxy()}

	mux := http.NewServeMux()

	mux.HandleFunc(consts.PLAY_PATH, authentication.AuthCheck(rt.play))
	mux.HandleFunc(consts.QUEUE_PATH, authentication.AuthCheck(rt.queue))

	fileServer := http.FileServer(http.Dir("site"))
	mux.HandleFunc(consts.DEFAULT_PATH, authentication.AuthCheck(fileServer.ServeHTTP))

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}

	log.Println("Starting server on port " + port + " ...")
	log.Println("Server stopped: ", srv.ListenAndServe())
}
