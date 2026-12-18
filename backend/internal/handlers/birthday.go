package handlers

import (
	"net/http"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/gin-gonic/gin"

	"kasirin-backend/internal/middleware"
)

// withinBirthday: apakah hari ini berada dalam ±days dari ulang tahun (tahun lahir diabaikan).
func withinBirthday(birthday string, now time.Time, days int) bool {
	b, err := time.Parse("2006-01-02", birthday)
	if err != nil {
		return false
	}
	today := now.In(wibZone)
	for _, y := range []int{today.Year() - 1, today.Year(), today.Year() + 1} {
		d := time.Date(y, b.Month(), b.Day(), 12, 0, 0, 0, wibZone)
		diff := today.Sub(d).Hours() / 24
		if diff >= -float64(days)-0.5 && diff <= float64(days)+0.5 {
			return true
		}
	}
	return false
}

func (h H) SaveBirthday(c *gin.Context) {
	var in struct {
		Birthday string `json:"birthday" binding:"datetime=2006-01-02"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "tanggal lahir tidak valid")
		return
	}
	_, err := h.customerRef(middleware.User(c).CafeID, c.Param("phone")).Update(c, []firestore.Update{{Path: "birthday", Value: in.Birthday}})
	if err != nil {
		fail(c, http.StatusNotFound, "pelanggan tidak ditemukan")
		return
	}
	c.Status(http.StatusNoContent)
}
