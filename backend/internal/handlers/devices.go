package handlers

import (
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/gin-gonic/gin"

	"kasirin-backend/internal/middleware"
	"kasirin-backend/internal/models"
)

const colDevices = "devices"

var devicePattern = regexp.MustCompile(`^[A-Za-z0-9]{16,40}$`)

type device struct {
	ID        string    `firestore:"id" json:"id"`
	CafeID    string    `firestore:"cafe_id" json:"-"`
	UserUID   string    `firestore:"user_uid" json:"user_uid"`
	UserName  string    `firestore:"user_name" json:"user_name"`
	DeviceID  string    `firestore:"device_id" json:"device_id"`
	Label     string    `firestore:"label" json:"label"`
	IP        string    `firestore:"ip" json:"ip"`
	FirstSeen time.Time `firestore:"first_seen" json:"first_seen"`
	LastSeen  time.Time `firestore:"last_seen" json:"last_seen"`
	Revoked   bool      `firestore:"revoked" json:"revoked"`
}

// deviceLabel meringkas User-Agent menjadi nama yang mudah dikenali.
func deviceLabel(ua string) string {
	os, browser := "Perangkat lain", "Browser"
	for _, p := range [][2]string{{"iPhone", "iPhone"}, {"iPad", "iPad"}, {"Android", "Android"}, {"Windows", "Windows"}, {"Macintosh", "Mac"}, {"Linux", "Linux"}} {
		if strings.Contains(ua, p[0]) {
			os = p[1]
			break
		}
	}
	for _, p := range [][2]string{{"Edg/", "Edge"}, {"OPR/", "Opera"}, {"Chrome/", "Chrome"}, {"Firefox/", "Firefox"}, {"Safari/", "Safari"}} {
		if strings.Contains(ua, p[0]) {
			browser = p[1]
			break
		}
	}
	return browser + " di " + os
}

// touchDevice dicatat saat login: perangkat baru muncul di daftar owner.
func (h H) touchDevice(c *gin.Context, u models.User) {
	id := c.GetHeader("X-Device-Id")
	if !devicePattern.MatchString(id) || u.Role == models.RoleSuperadmin {
		return
	}
	ref := h.FB.Store.Collection(colDevices).Doc(u.UID + "_" + id)
	now := time.Now()
	d := device{ID: ref.ID, CafeID: u.CafeID, UserUID: u.UID, UserName: u.Name, DeviceID: id,
		Label: deviceLabel(c.GetHeader("User-Agent")), IP: middleware.ClientIP(c), FirstSeen: now, LastSeen: now}
	if snap, err := ref.Get(c); err == nil {
		var old device
		if snap.DataTo(&old) == nil {
			d.FirstSeen, d.Revoked = old.FirstSeen, old.Revoked
		}
	}
	_, _ = ref.Set(c, d)
}

func (h H) Devices(c *gin.Context) {
	docs, err := h.FB.Store.Collection(colDevices).Where("cafe_id", "==", middleware.User(c).CafeID).Documents(c).GetAll()
	if err != nil {
		fail(c, http.StatusInternalServerError, "gagal memuat perangkat")
		return
	}
	list := decode[device](docs)
	sort.Slice(list, func(i, j int) bool { return list[i].LastSeen.After(list[j].LastSeen) })
	c.JSON(http.StatusOK, list)
}

// SetDevice: revoke memblokir perangkat (berlaku dalam ±30 detik), allow membukanya lagi.
func (h H) SetDevice(c *gin.Context) {
	action := c.Param("action")
	ref := h.FB.Store.Collection(colDevices).Doc(c.Param("id"))
	snap, err := ref.Get(c)
	if (action != "revoke" && action != "allow") || err != nil || snap.Data()["cafe_id"] != middleware.User(c).CafeID {
		fail(c, http.StatusNotFound, "perangkat tidak ditemukan")
		return
	}
	_, err = ref.Update(c, []firestore.Update{{Path: "revoked", Value: action == "revoke"}})
	done(c, err)
}
