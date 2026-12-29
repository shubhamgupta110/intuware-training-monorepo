package main

import (
	"log"
	"net/http"
	"os"

	"B3-Authentication/internal/api"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	serverPort := os.Getenv("PORT")

	if serverPort == "" {
		serverPort = "8080"
	}

	config, configError := api.LoadConfig(version, os.Getenv)

	if configError != nil {
		log.Fatalf("invalid configuration: %v", configError)
	}

	server, serverError := api.NewServer(config)

	if serverError != nil {
		log.Fatalf("cannot create server: %v", serverError)
	}

	log.Printf("listening on :%s (version %s)", serverPort, version)
	log.Fatal(http.ListenAndServe(":"+serverPort, server))
}
