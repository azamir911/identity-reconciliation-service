package main

import (
	"log"
	"net/http"
	"os"

	"github.com/azamir911/identity-reconciliation-service/internal/api"
	"github.com/azamir911/identity-reconciliation-service/internal/application"
	"github.com/azamir911/identity-reconciliation-service/internal/infrastructure"
)

func main() {
	addr := ":8080"
	if v := os.Getenv("ADDR"); v != "" {
		addr = v
	}

	store := infrastructure.NewStore()
	svc := application.NewService(store)
	h := api.NewHandler(svc)

	mux := http.NewServeMux()
	mux.HandleFunc("/collect", h.Collect)
	mux.HandleFunc("/update", h.Update)
	mux.HandleFunc("/metrics", h.Metrics)

	log.Printf("listening on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}
