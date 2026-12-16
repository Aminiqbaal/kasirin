package handlers

import (
	"net/http"
	"sort"
	"time"

	"github.com/gin-gonic/gin"

	"kasirin-backend/internal/middleware"
	"kasirin-backend/internal/models"
)

const (
	colSchedule = "schedules"
	colShiftDef = "shift_settings"
)

type shiftDef struct {
	Name  string `firestore:"name" json:"name" binding:"required,max=20"`
	Start string `firestore:"start" json:"start" binding:"len=5"`
	End   string `firestore:"end" json:"end" binding:"len=5"`
}

type scheduleEntry struct {
	CafeID   string `firestore:"cafe_id" json:"-"`
	UserUID  string `firestore:"user_uid" json:"user_uid"`
	UserName string `firestore:"user_name" json:"user_name"`
	Date     string `firestore:"date" json:"date"`
	Shift    string `firestore:"shift" json:"shift"`
	Start    string `firestore:"start" json:"start"`
	End      string `firestore:"end" json:"end"`
}

var defaultShifts = []shiftDef{{"Pagi", "07:00", "15:00"}, {"Siang", "11:00", "19:00"}, {"Malam", "15:00", "23:00"}}

// resolveShift: "libur" tidak punya jam kerja.
func resolveShift(defs []shiftDef, name string) (start, end string, ok bool) {
	if name == "libur" {
		return "", "", true
	}
	for _, d := range defs {
		if d.Name == name {
			return d.Start, d.End, true
		}
	}
	return "", "", false
}

func (h H) shiftDefs(c *gin.Context, cafeID string) []shiftDef {
	snap, err := h.FB.Store.Collection(colShiftDef).Doc(cafeID).Get(c)
	var s struct {
		Shifts []shiftDef `firestore:"shifts"`
	}
	if err != nil || snap.DataTo(&s) != nil || len(s.Shifts) == 0 {
		return defaultShifts
	}
	return s.Shifts
}

func (h H) ScheduleView(c *gin.Context) {
	cafeID := middleware.User(c).CafeID
	from, err := time.Parse("2006-01-02", c.Query("from"))
	if err != nil {
		fail(c, http.StatusBadRequest, "tanggal awal pekan tidak valid")
		return
	}
	to := from.AddDate(0, 0, 6).Format("2006-01-02")
	users, e1 := h.FB.Store.Collection(models.ColUsers).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	rows, e2 := h.FB.Store.Collection(colSchedule).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	if e1 != nil || e2 != nil {
		fail(c, http.StatusInternalServerError, "gagal memuat jadwal")
		return
	}
	staff := []gin.H{}
	for _, u := range decode[models.User](users) {
		if u.Role == models.RoleKasir && u.Active {
			staff = append(staff, gin.H{"uid": u.UID, "name": u.Name})
		}
	}
	entries := []scheduleEntry{}
	for _, e := range decode[scheduleEntry](rows) {
		if e.Date >= c.Query("from") && e.Date <= to {
			entries = append(entries, e)
		}
	}
	c.JSON(http.StatusOK, gin.H{"staff": staff, "entries": entries, "shifts": h.shiftDefs(c, cafeID)})
}

func (h H) SaveSchedule(c *gin.Context) {
	var in struct {
		UID   string `json:"user_uid" binding:"required"`
		Date  string `json:"date" binding:"datetime=2006-01-02"`
		Shift string `json:"shift" binding:"max=20"` // kosong = hapus
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "karyawan, tanggal, dan shift wajib valid")
		return
	}
	u := middleware.User(c)
	snap, err := h.FB.Store.Collection(models.ColUsers).Doc(in.UID).Get(c)
	var staff models.User
	if err != nil || snap.DataTo(&staff) != nil || staff.CafeID != u.CafeID || staff.Role != models.RoleKasir {
		fail(c, http.StatusNotFound, "karyawan tidak ditemukan")
		return
	}
	ref := h.FB.Store.Collection(colSchedule).Doc(u.CafeID + "_" + in.UID + "_" + in.Date)
	if in.Shift == "" {
		_, err = ref.Delete(c)
		done(c, err)
		return
	}
	start, end, ok := resolveShift(h.shiftDefs(c, u.CafeID), in.Shift)
	if !ok {
		fail(c, http.StatusBadRequest, "shift tidak dikenal")
		return
	}
	_, err = ref.Set(c, scheduleEntry{CafeID: u.CafeID, UserUID: in.UID, UserName: staff.Name, Date: in.Date, Shift: in.Shift, Start: start, End: end})
	done(c, err)
}

func (h H) SaveShiftDefs(c *gin.Context) {
	var in struct {
		Shifts []shiftDef `json:"shifts" binding:"required,min=1,max=6,dive"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "nama shift dan jam (HH:MM) wajib diisi")
		return
	}
	for _, s := range in.Shifts {
		if _, e1 := time.Parse("15:04", s.Start); e1 != nil || s.Name == "libur" {
			fail(c, http.StatusBadRequest, "jam atau nama shift tidak valid")
			return
		}
		if _, e2 := time.Parse("15:04", s.End); e2 != nil {
			fail(c, http.StatusBadRequest, "jam selesai tidak valid")
			return
		}
	}
	_, err := h.FB.Store.Collection(colShiftDef).Doc(middleware.User(c).CafeID).Set(c, map[string]interface{}{"shifts": in.Shifts})
	done(c, err)
}

// MySchedule: jadwal milik pengguna yang login mulai hari ini.
func (h H) MySchedule(c *gin.Context) {
	u := middleware.User(c)
	docs, err := h.FB.Store.Collection(colSchedule).Where("cafe_id", "==", u.CafeID).Where("user_uid", "==", u.UID).Documents(c).GetAll()
	if err != nil {
		fail(c, http.StatusInternalServerError, "gagal memuat jadwal")
		return
	}
	today := time.Now().In(wibZone).Format("2006-01-02")
	list := []scheduleEntry{}
	for _, e := range decode[scheduleEntry](docs) {
		if e.Date >= today {
			list = append(list, e)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Date < list[j].Date })
	c.JSON(http.StatusOK, list[:min(len(list), 14)])
}

