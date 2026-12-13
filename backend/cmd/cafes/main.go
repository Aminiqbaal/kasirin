package main

import (
	"context"
	"fmt"
	"log"

	"kasirin-backend/internal/config"
	"kasirin-backend/internal/firebase"
	"kasirin-backend/internal/models"
)

func main() {
	ctx := context.Background()
	fb, err := firebase.New(ctx, config.Load())
	if err != nil {
		log.Fatal(err)
	}
	defer fb.Close()
	docs, err := fb.Store.Collection(models.ColCafes).Documents(ctx).GetAll()
	if err != nil {
		log.Fatal(err)
	}
	if len(docs) == 0 {
		fmt.Println("BELUM ADA KAFE")
	}
	for _, d := range docs {
		fmt.Println("ID:", d.Ref.ID, "| nama:", d.Data()["name"])
	}
}
