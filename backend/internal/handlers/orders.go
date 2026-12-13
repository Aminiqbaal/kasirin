package handlers

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"kasirin-backend/internal/models"
	"kasirin-backend/internal/pdf"
	"kasirin-backend/internal/qris"
)

func (h H) order(c *gin.Context) (o models.Order, ok bool) {
	snap, err := h.FB.Store.Collection(models.ColOrders).Doc(c.Param("id")).Get(c)
	if err != nil || snap.DataTo(&o) != nil {
		fail(c, http.StatusNotFound, "pesanan tidak ditemukan")
		return o, false
	}
	o.ID = snap.Ref.ID
	return o, true
}

// OrderQRIS publik: nominal selalu diambil dari database, bukan dari pelanggan.
func (h H) OrderQRIS(c *gin.Context) {
	o, ok := h.order(c)
	if !ok {
		return
	}
	var cafe models.Cafe
	snap, err := h.FB.Store.Collection(models.ColCafes).Doc(o.CafeID).Get(c)
	if err != nil || snap.DataTo(&cafe) != nil || !cafe.HasAccess(time.Now()) {
		fail(c, http.StatusPaymentRequired, "pemesanan sedang tidak tersedia")
		return
	}
	if o.PaymentStatus == "paid" || o.Status == "batal" {
		fail(c, http.StatusConflict, "pesanan tidak menunggu pembayaran")
		return
	}
	payload, err := qris.Dynamic(cafe.QRISPayload, o.Total)
	if err != nil {
		fail(c, http.StatusUnprocessableEntity, "QRIS kafe belum diatur dengan benar")
		return
	}
	c.JSON(http.StatusOK, gin.H{"payload": payload, "amount": o.Total})
}

func (h H) Receipt(c *gin.Context) {
	o, ok := h.order(c)
	if !ok {
		return
	}
	cafe := c.MustGet("cafe").(models.Cafe)
	if o.CafeID != cafe.ID {
		fail(c, http.StatusNotFound, "pesanan tidak ditemukan")
		return
	}
	width := 58.0
	if q := c.Query("width"); q == "80" || (q == "" && cafe.ReceiptWidth == 80) {
		width = 80
	}
	data, err := pdf.Receipt(c, cafe, o, width)
	if err != nil {
		fail(c, http.StatusInternalServerError, "gagal membuat struk")
		return
	}
	c.Header("Content-Disposition", `inline; filename="struk-`+o.ID+`.pdf"`)
	c.Data(http.StatusOK, "application/pdf", data)
}
