package main

import (
	"log"
	"net/http"
	"os"

	"dart-backend/internal/calibration"
	"dart-backend/internal/darthit"
	"dart-backend/internal/game"
	"dart-backend/internal/gamebusiness"
	"dart-backend/internal/sqlite"
	"dart-backend/internal/stream"
)

func main() {
	db, err := sqlite.Open()
	if err != nil {
		log.Fatalf("Cannot open database: %v", err)
	}
	defer db.Close()

	gameBusinessService := gamebusiness.New()
	gameService := game.NewService(db, gameBusinessService)
	dartHitService := darthit.NewService(gameService, gameBusinessService)
	streamService := stream.NewService()
	calibrationService := calibration.NewService()

	mux := http.NewServeMux()
	game.RegisterRoutes(mux, gameService)
	darthit.RegisterRoutes(mux, dartHitService)
	stream.RegisterRoutes(mux, streamService)
	calibration.RegisterRoutes(mux, calibrationService)

	port := os.Getenv("port")
	if port == "" {
		port = "3000"
	}

	log.Printf("🎯 Server started on port %s !", port)
	if err := http.ListenAndServe(":"+port, mux); err != nil {
		log.Fatal(err)
	}
}
