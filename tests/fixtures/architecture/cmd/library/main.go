// Command library serves the front desk of a small library.
package main

import (
	"log"
	"net/http"
	"time"

	"example.com/library/internal/fees"
	"example.com/library/internal/httpapi"
	"example.com/library/internal/loan"
	"example.com/library/internal/memstore"
	"example.com/library/internal/report"
)

func main() {
	calculator, err := fees.NewRegistry().Build("daily", fees.Config{CentsPerDay: 25})
	if err != nil {
		log.Fatal(err)
	}
	store := memstore.New()
	desk := loan.NewDesk(store, time.Now)

	mux := http.NewServeMux()
	mux.Handle("/", httpapi.New(desk, fees.NewCashier(calculator)))
	mux.Handle("GET /overdue", report.Overdue(store, time.Now))
	server := &http.Server{Addr: "localhost:8080", Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(server.ListenAndServe())
}
