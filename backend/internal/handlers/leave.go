package handlers

import (
	"net/http"
	"sort"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/gin-gonic/gin"

	"kasirin-backend/internal/middleware"
	"kasirin-backend/internal/models"
)

type leave struct {
	ID       string `firestore:"id" json:"id"`
	CafeID   string `firestore:"cafe_id" json:"-"`
	UserUID  string `firestore:"user_uid" json:"user_uid"`
	UserName string `firestore:"user_name" json:"user_name"`
	Type     string `firestore:"type" json:"type"` // cuti | sakit | izin (izin tidak dibayar)
	From     string `firestore:"from" json:"from"`
	To       string `firestore:"to" json:"to"`
	Days     int    `firestore:"days" json:"days"`
	Reason   string `firestore:"reason" json:"reason"`
	Status   string `firestore:"status" json:"status"` // menunggu | disetujui | ditolak
}

func (h H) Leaves(c *gin.Context) {
	u := middleware.User(c)
	docs, err := h.FB.Store.Collection(colLeaves).Where("cafe_id", "==", u.CafeID).Documents(c).GetAll()
	if err != nil {
		fail(c, http.StatusInternalServerError, "gagal memuat cuti")
		return
	}
	list := []leave{}
	for _, l := range decode[leave](docs) {
		if u.Role == models.RoleOwner || l.UserUID == u.UID {
			list = append(list, l)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].From > list[j].From })
	c.JSON(http.StatusOK, list)
}

func (h H) RequestLeave(c *gin.Context) {
	var in struct {
		Type   string `json:"type" binding:"oneof=cuti sakit izin"`
		From   string `json:"from" binding:"datetime=2006-01-02"`
		To     string `json:"to" binding:"datetime=2006-01-02"`
		Reason string `json:"reason" binding:"required,max=150"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "isi jenis, tanggal, dan alasan")
		return
	}
	from, _ := time.Parse("2006-01-02", in.From)
	to, _ := time.Parse("2006-01-02", in.To)
	days := int(to.Sub(from).Hours()/24) + 1
	if days < 1 || days > 30 {
		fail(c, http.StatusBadRequest, "rentang tanggal 1 sampai 30 hari")
		return
	}
	u := middleware.User(c)
	ref := h.FB.Store.Collection(colLeaves).NewDoc()
	_, err := ref.Create(c, leave{ID: ref.ID, CafeID: u.CafeID, UserUID: u.UID, UserName: u.Name, Type: in.Type,
		From: in.From, To: in.To, Days: days, Reason: in.Reason, Status: "menunggu"})
	done(c, err)
}

func (h H) DecideLeave(c *gin.Context) {
	status := map[string]string{"approve": "disetujui", "reject": "ditolak"}[c.Param("decision")]
	ref := h.FB.Store.Collection(colLeaves).Doc(c.Param("id"))
	snap, err := ref.Get(c)
	var l leave
	if status == "" || err != nil || snap.DataTo(&l) != nil || l.CafeID != middleware.User(c).CafeID || l.Status != "menunggu" {
		fail(c, http.StatusConflict, "pengajuan tidak bisa diproses")
		return
	}
	_, err = ref.Update(c, []firestore.Update{{Path: "status", Value: status}})
	done(c, err)
}
