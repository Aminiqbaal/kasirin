package main

import (
	"context"
	"log"

	"kasirin-backend/internal/app"
	"kasirin-backend/internal/config"
	"kasirin-backend/internal/firebase"
)

func main() {
	cfg := config.Load()

	fb, err := firebase.New(context.Background(), cfg)
	if err != nil {
		log.Fatal(err)
	}
	defer fb.Close()

	router, err := app.NewRouter(cfg, fb)
	if err != nil {
		log.Fatal(err)
	}

	log.Fatal(router.Run(":" + cfg.Port))
}
