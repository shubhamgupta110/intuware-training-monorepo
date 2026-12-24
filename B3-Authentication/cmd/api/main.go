package main

import (
	"log"
	"net/http"
	"os"

	"b1-hello-api/internal/api"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	serverPort := os.Getenv("PORT")

	if serverPort == "" {
		serverPort = "8080"
	}

	log.Printf("listening on :%s (version %s)", serverPort, version)
	log.Fatal(http.ListenAndServe(":"+serverPort, api.NewServer(version)))
}
