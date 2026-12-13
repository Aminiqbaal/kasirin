package handler

import (
	"context"
	"net/http"
	"sync"

	"kasirin-backend/internal/app"
	"kasirin-backend/internal/config"
	"kasirin-backend/internal/firebase"
)

var (
	once    sync.Once
	router  http.Handler
	initErr error
)

func Handler(w http.ResponseWriter, r *http.Request) {
	once.Do(func() {
		cfg := config.Load()

		fb, err := firebase.New(context.Background(), cfg)
		if err != nil {
			initErr = err
			return
		}

		engine, err := app.NewRouter(cfg, fb)
		if err != nil {
			_ = fb.Close()
			initErr = err
			return
		}

		router = engine
	})

	if initErr != nil {
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	router.ServeHTTP(w, r)
}
