package handlers

import (
	"context"
	"errors"
	"net/http"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/gin-gonic/gin"

	"kasirin-backend/internal/middleware"
	"kasirin-backend/internal/models"
	"kasirin-backend/internal/qris"
)

func (h H) paymentSettings(c *gin.Context) (s models.PaymentSettings, err error) {
	snap, err := h.FB.Store.Collection(models.ColSettings).Doc(models.DocPayment).Get(c)
	if err != nil {
		return s, err
	}
	return s, snap.DataTo(&s)
}

func (h H) subscriptions(c *gin.Context, q firestore.Query) ([]models.Subscription, error) {
	docs, err := q.Documents(c).GetAll()
	list := []models.Subscription{}
	for _, d := range docs {
		var s models.Subscription
		if d.DataTo(&s) == nil {
			list = append(list, s)
		}
	}
	return list, err
}

// Billing sengaja tanpa SubscriptionGuard agar owner yang kedaluwarsa bisa membayar.
func (h H) Billing(c *gin.Context) {
	id := middleware.User(c).CafeID
	snap, err := h.FB.Store.Collection(models.ColCafes).Doc(id).Get(c)
	var cafe models.Cafe
	settings, serr := h.paymentSettings(c)
	history, herr := h.subscriptions(c, h.FB.Store.Collection(models.ColSubscriptions).Where("cafe_id", "==", id))
	if err != nil || snap.DataTo(&cafe) != nil || serr != nil || herr != nil {
		fail(c, http.StatusInternalServerError, "gagal memuat tagihan")
		return
	}
	payloads := map[string]string{}
	for _, p := range settings.Plans {
		if v, err := qris.Dynamic(settings.QRISPayload, p.Price); err == nil {
			payloads[p.ID] = v
		}
	}
	c.JSON(http.StatusOK, gin.H{"cafe": cafe, "plans": settings.Plans, "bank": settings.Bank, "qris": payloads, "history": history})
}

func (h H) RequestRenewal(c *gin.Context) {
	var in struct {
		PlanID    string `json:"plan_id" binding:"required"`
		Reference string `json:"reference" binding:"required,min=4,max=100"`
		Proof     string `json:"proof_url" binding:"required"`
	}
	if c.ShouldBindJSON(&in) != nil || !validImage(in.Proof, 300_000) {
		fail(c, http.StatusBadRequest, "pilih paket, lampirkan bukti, dan isi nomor referensi transfer")
		return
	}
	settings, err := h.paymentSettings(c)
	var plan *models.Plan
	for i := range settings.Plans {
		if settings.Plans[i].ID == in.PlanID {
			plan = &settings.Plans[i]
		}
	}
	if err != nil || plan == nil {
		fail(c, http.StatusBadRequest, "paket tidak tersedia")
		return
	}
	db := h.FB.Store
	cafeID := middleware.User(c).CafeID
	cafeRef := db.Collection(models.ColCafes).Doc(cafeID)
	ref := db.Collection(models.ColSubscriptions).NewDoc()
	err = db.RunTransaction(c, func(_ context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(cafeRef)
		if err != nil {
			return err
		}
		var cafe models.Cafe
		if err := snap.DataTo(&cafe); err != nil {
			return err
		}
		pending, err := tx.Documents(db.Collection(models.ColSubscriptions).Where("cafe_id", "==", cafeID).Where("status", "==", "pending")).GetAll()
		if err != nil {
			return err
		}
		if len(pending) > 0 {
			return errors.New("masih ada pembayaran yang menunggu verifikasi")
		}
		if err := tx.Create(ref, models.Subscription{ID: ref.ID, CafeID: cafeID, Plan: *plan, Note: in.Reference, ProofURL: in.Proof, Status: "pending", CreatedAt: time.Now()}); err != nil {
			return err
		}
		if cafe.Status != models.CafeActive { // jangan membuka akses kafe yang disuspend
			return nil
		}
		return tx.Update(cafeRef, []firestore.Update{{Path: "status", Value: models.CafePendingPayment}})
	})
	if err != nil {
		fail(c, http.StatusConflict, err.Error())
		return
	}
	c.Status(http.StatusNoContent)
}

func (h H) Overview(c *gin.Context) {
	docs, err := h.FB.Store.Collection(models.ColCafes).Documents(c).GetAll()
	subs, serr := h.subscriptions(c, h.FB.Store.Collection(models.ColSubscriptions).Query)
	settings, perr := h.paymentSettings(c)
	if err != nil || serr != nil || perr != nil {
		fail(c, http.StatusInternalServerError, "gagal memuat data")
		return
	}
	cafes := []models.Cafe{}
	for _, d := range docs {
		var cafe models.Cafe
		if d.DataTo(&cafe) == nil {
			cafes = append(cafes, cafe)
		}
	}
	var revenue int64
	pending := []models.Subscription{}
	for _, s := range subs {
		switch s.Status {
		case "approved":
			revenue += s.Plan.Price
		case "pending":
			pending = append(pending, s)
		}
	}
	users, uerr := h.FB.Store.Collection(models.ColUsers).Where("role", "==", "owner").Documents(c).GetAll()
	if uerr != nil {
		fail(c, http.StatusInternalServerError, "gagal memuat owner")
		return
	}
	owners := map[string]string{}
	for _, u := range decode[models.User](users) {
		owners[u.UID] = u.Name + " (" + u.Email + ")"
	}
	c.JSON(http.StatusOK, gin.H{"owners": owners, "cafes": cafes, "pending": pending, "revenue": revenue, "settings": settings})
}

// DecideSubscription: approve memperpanjang dari tanggal jatuh tempo atau hari ini, mana yang lebih akhir.
func (h H) DecideSubscription(c *gin.Context) {
	decision := c.Param("decision")
	if decision != "approve" && decision != "reject" {
		fail(c, http.StatusBadRequest, "keputusan tidak dikenal")
		return
	}
	db := h.FB.Store
	ref := db.Collection(models.ColSubscriptions).Doc(c.Param("id"))
	err := db.RunTransaction(c, func(_ context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(ref)
		if err != nil {
			return err
		}
		var s models.Subscription
		if err := snap.DataTo(&s); err != nil || s.Status != "pending" {
			return errors.New("pembayaran sudah diproses")
		}
		cafeRef := db.Collection(models.ColCafes).Doc(s.CafeID)
		cs, err := tx.Get(cafeRef)
		if err != nil {
			return err
		}
		var cafe models.Cafe
		if err := cs.DataTo(&cafe); err != nil {
			return err
		}
		now := time.Now()
		result := "rejected"
		var changes []firestore.Update
		if decision == "approve" {
			result = "approved"
			start := cafe.SubscriptionEndDate
			if start.Before(now) {
				start = now
			}
			changes = []firestore.Update{{Path: "status", Value: models.CafeActive}, {Path: "plan_id", Value: s.Plan.ID},
				{Path: "subscription_end_date", Value: start.AddDate(0, s.Plan.DurationMonths, 0)}}
		} else if cafe.Status == models.CafePendingPayment {
			changes = []firestore.Update{{Path: "status", Value: models.CafeActive}}
		}
		if err := tx.Update(ref, []firestore.Update{{Path: "status", Value: result}, {Path: "verified_at", Value: now}}); err != nil {
			return err
		}
		if len(changes) == 0 {
			return nil
		}
		return tx.Update(cafeRef, changes)
	})
	if err != nil {
		fail(c, http.StatusConflict, err.Error())
		return
	}
	c.Status(http.StatusNoContent)
}

func (h H) SetCafeStatus(c *gin.Context) {
	var in struct {
		Status models.CafeStatus `json:"status" binding:"required,oneof=Active Suspended"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "status tidak valid")
		return
	}
	_, err := h.FB.Store.Collection(models.ColCafes).Doc(c.Param("cafe")).Update(c, []firestore.Update{{Path: "status", Value: in.Status}})
	done(c, err)
}

func (h H) SavePaymentSettings(c *gin.Context) {
	var in models.PaymentSettings
	if c.ShouldBindJSON(&in) != nil || len(in.Plans) == 0 {
		fail(c, http.StatusBadRequest, "data tidak valid")
		return
	}
	for _, p := range in.Plans {
		if p.ID == "" || p.Price <= 0 || p.DurationMonths <= 0 {
			fail(c, http.StatusBadRequest, "harga dan durasi paket harus lebih dari nol")
			return
		}
	}
	if in.QRISPayload != "" {
		if _, err := qris.Dynamic(in.QRISPayload, 1000); err != nil {
			fail(c, http.StatusBadRequest, "payload QRIS tidak valid")
			return
		}
	}
	_, err := h.FB.Store.Collection(models.ColSettings).Doc(models.DocPayment).Set(c, in)
	done(c, err)
}
