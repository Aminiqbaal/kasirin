package handlers

import (
	"context"
	"net/http"

	"cloud.google.com/go/firestore"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"kasirin-backend/internal/middleware"
	"kasirin-backend/internal/models"
	"kasirin-backend/internal/qris"
)

func done(c *gin.Context, err error) {
	if err != nil {
		fail(c, http.StatusInternalServerError, "gagal menyimpan")
		return
	}
	c.Status(http.StatusNoContent)
}

func (h H) UpdateProfile(c *gin.Context) {
	var in struct {
		Name    string             `json:"name" binding:"required,max=60"`
		Address string             `json:"address" binding:"max=200"`
		Footer  string             `json:"receipt_footer" binding:"max=200"`
		Tax     int64              `json:"tax_percent" binding:"min=0,max=100"`
		Service int64              `json:"service_percent" binding:"min=0,max=100"`
		Bank    models.BankAccount `json:"bank"`
		QRIS    string             `json:"qris_payload" binding:"max=1000"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "data profil tidak valid")
		return
	}
	if in.QRIS != "" {
		if _, err := qris.Dynamic(in.QRIS, 1000); err != nil {
			fail(c, http.StatusBadRequest, "payload QRIS tidak valid")
			return
		}
	}
	_, err := h.FB.Store.Collection(models.ColCafes).Doc(middleware.User(c).CafeID).Update(c, []firestore.Update{
		{Path: "name", Value: in.Name}, {Path: "address", Value: in.Address},
		{Path: "receipt_footer", Value: in.Footer}, {Path: "bank", Value: in.Bank},
		{Path: "qris_payload", Value: in.QRIS},
		{Path: "tax_percent", Value: in.Tax}, {Path: "service_percent", Value: in.Service},
	})
	done(c, err)
}

// SaveMenu membuat menu baru (tanpa :id) atau mengubah menu milik kafe sendiri.
func (h H) SaveMenu(c *gin.Context) {
	var m models.Menu
	if c.ShouldBindJSON(&m) != nil || m.Name == "" || m.Price <= 0 {
		fail(c, http.StatusBadRequest, "nama dan harga wajib diisi")
		return
	}
	col := h.FB.Store.Collection(models.ColMenus)
	ref := col.NewDoc()
	if id := c.Param("id"); id != "" {
		ref = col.Doc(id)
		if !h.ownMenu(c, ref) {
			return
		}
	}
	if len([]rune(m.Description)) > 200 {
		fail(c, http.StatusBadRequest, "deskripsi maksimal 200 huruf")
		return
	}
	if !validImage(m.PhotoURL, 60_000) {
		fail(c, http.StatusBadRequest, "foto menu tidak valid atau terlalu besar")
		return
	}
	if err := h.checkExtras(c, middleware.User(c).CafeID, ref.ID, m); err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	m.ID, m.CafeID = ref.ID, middleware.User(c).CafeID
	err := h.FB.Store.RunTransaction(c, func(_ context.Context, tx *firestore.Transaction) error {
		var old models.Menu
		if c.Param("id") != "" {
			snap, err := tx.Get(ref)
			if err != nil {
				return err
			}
			if err := snap.DataTo(&old); err != nil {
				return err
			}
		}
		m.TrackStock, m.Stock, m.MinStock, m.Unit = old.TrackStock, old.Stock, old.MinStock, old.Unit
		m.TrackSerial, m.ReorderPoint, m.MaxStock = old.TrackSerial, old.ReorderPoint, old.MaxStock
		return tx.Set(ref, m)
	})
	done(c, err)
}

func (h H) ownMenu(c *gin.Context, ref *firestore.DocumentRef) bool {
	snap, err := ref.Get(c)
	var m models.Menu
	if err != nil || snap.DataTo(&m) != nil || m.CafeID != middleware.User(c).CafeID {
		fail(c, http.StatusNotFound, "menu tidak ditemukan")
		return false
	}
	return true
}

func (h H) DeleteMenu(c *gin.Context) {
	ref := h.FB.Store.Collection(models.ColMenus).Doc(c.Param("id"))
	if h.ownMenu(c, ref) {
		_, err := ref.Delete(c)
		done(c, err)
	}
}

func (h H) CreateTable(c *gin.Context) {
	var in struct {
		Number string `json:"number" binding:"required,alphanum,max=10"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "nomor meja hanya huruf dan angka")
		return
	}
	cafe := middleware.User(c).CafeID
	id := cafe + "_" + in.Number
	_, err := h.FB.Store.Collection(models.ColTables).Doc(id).Create(c,
		models.Table{ID: id, CafeID: cafe, Number: in.Number, Status: "kosong"})
	if status.Code(err) == codes.AlreadyExists {
		fail(c, http.StatusConflict, "nomor meja sudah ada")
		return
	}
	done(c, err)
}

func (h H) DeleteTable(c *gin.Context) {
	id := middleware.User(c).CafeID + "_" + c.Param("number")
	_, err := h.FB.Store.Collection(models.ColTables).Doc(id).Delete(c)
	done(c, err)
}
