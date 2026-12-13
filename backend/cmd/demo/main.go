// Isi data contoh: go run ./cmd/demo CAFE_ID [PAYLOAD_QRIS]
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"cloud.google.com/go/firestore"

	"kasirin-backend/internal/config"
	"kasirin-backend/internal/firebase"
	"kasirin-backend/internal/models"
)

func main() {
	if len(os.Args) < 2 {
		log.Fatal("pakai: go run ./cmd/demo CAFE_ID [PAYLOAD_QRIS]")
	}
	ctx, id := context.Background(), os.Args[1]
	fb, err := firebase.New(ctx, config.Load())
	if err != nil {
		log.Fatal(err)
	}
	defer fb.Close()
	cafe := fb.Store.Collection(models.ColCafes).Doc(id)
	if _, err := cafe.Get(ctx); err != nil {
		log.Fatal("kafe tidak ditemukan: ", err)
	}
	must := func(_ *firestore.WriteResult, err error) {
		if err != nil {
			log.Fatal(err)
		}
	}
	if len(os.Args) > 2 {
		must(cafe.Update(ctx, []firestore.Update{{Path: "qris_payload", Value: os.Args[2]}}))
	}
	for i, m := range []models.Menu{{Name: "Kopi Susu", Price: 18000}, {Name: "Roti Bakar", Price: 15000}} {
		ref := fb.Store.Collection(models.ColMenus).Doc(fmt.Sprintf("%sdemo%d", id, i))
		m.ID, m.CafeID, m.Available = ref.ID, id, true
		must(ref.Set(ctx, m))
	}
	for i := 1; i <= 5; i++ {
		n := fmt.Sprintf("%02d", i)
		key := id + "_" + n
		must(fb.Store.Collection(models.ColTables).Doc(key).Set(ctx, models.Table{ID: key, CafeID: id, Number: n, Status: "kosong"}))
	}
	log.Print("data contoh siap")
}
