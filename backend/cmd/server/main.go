package main

import (
	"log"
	"net/http"
	"os"

	"geofencing-alert-system/internal/db"
	"geofencing-alert-system/internal/httpapi"
	"geofencing-alert-system/internal/store"
)

func main() {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://geosentinel:geosentinel@localhost:5433/geosentinel?sslmode=disable"
	}
	sqlDB, err := db.Open(dbURL)
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer sqlDB.Close()

	s := store.New(sqlDB)
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	log.Printf("geofencing backend listening on :%s (PostGIS)", port)
	log.Fatal(http.ListenAndServe(":"+port, httpapi.NewHandler(sqlDB, s)))
}
