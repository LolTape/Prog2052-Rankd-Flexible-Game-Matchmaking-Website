package main

import (
	"log"
	"os"
	"time"

	"router/internal/consts"
	"router/internal/server"
)

// TIP <p>To run your code, right-click the code and select <b>Run</b>.</p> <p>Alternatively, click
// the <icon src="AllIcons.Actions.Execute"/> icon in the gutter and select the <b>Run</b> menu item from here.</p>
func main() {
	log.Println("Starting server, current time: ", consts.StartTime)

	// Handle port assignment (either based on environment variable, or local override)
	port := os.Getenv(consts.PortFromEnv)
	if port == "" {
		log.Println("$PORT has not been set. Default: 8080")
		port = "8080"
	} else {
		log.Println("$PORT has been set: ", port)
	}

	// Call function from server
	server.MainFunction(port)

	log.Println("Server stopped, current time: ", time.Now())
	log.Println("Total server uptime from start to stop in seconds: ", time.Since(consts.StartTime).Seconds())
}
