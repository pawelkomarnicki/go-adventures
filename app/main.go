package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"time"

	"go-adventures/app/adventure"
)

func main() {
	app, err := adventure.New(adventure.Config{
		DataFile:     envOrDefault("DATA_FILE", "data/adventures.json"),
		SecureCookie: os.Getenv("SECURE_COOKIE") == "true",
		OllamaURL:    envOrDefault("OLLAMA_URL", "http://127.0.0.1:11434"),
		OllamaModel:  envOrDefault("OLLAMA_MODEL", "qwen2.5:1.5b"),
	})
	if err != nil {
		log.Fatal(err)
	}

	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	go app.RunTriggerScheduler(context.Background(), ticker.C)

	server := &http.Server{
		Addr:              envOrDefault("ADDR", "127.0.0.1:8080"),
		Handler:           app.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    32768,
	}
	log.Printf("Go Adventures listening on %s", server.Addr)
	log.Fatal(server.ListenAndServe())
}

func envOrDefault(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
