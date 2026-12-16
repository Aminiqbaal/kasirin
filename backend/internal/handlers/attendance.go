package handlers

import (
	"context"
	"errors"
	"math"
	"net/http"
	"sort"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"kasirin-backend/internal/middleware"
	"kasirin-backend/internal/models"
)

const colAttendance = "attendance"

type attendance struct {
	CafeID   string     `firestore:"cafe_id" json:"-"`
	UserUID  string     `firestore:"user_uid" json:"user_uid"`
	UserName string     `firestore:"user_name" json:"user_name"`
	Date     string     `firestore:"date" json:"date"`
	In       time.Time  `firestore:"check_in" json:"check_in"`
	Out      *time.Time `firestore:"check_out" json:"check_out"`
	Late     bool       `firestore:"late" json:"late"`
	Overtime int        `firestore:"overtime_minutes" json:"overtime_minutes"`
	Worked   int        `firestore:"worked_minutes" json:"worked_minutes"`
}

// distance memakai rumus haversine, hasil dalam meter.
func distance(lat1, lng1, lat2, lng2 float64) float64 {
	rad := math.Pi / 180
	a := math.Pow(math.Sin((lat2-lat1)*rad/2), 2) +
		math.Cos(lat1*rad)*math.Cos(lat2*rad)*math.Pow(math.Sin((lng2-lng1)*rad/2), 2)
	return 6371000 * 2 * math.Asin(math.Sqrt(a))
}

type position struct {
	Lat float64 `json:"lat" binding:"min=-90,max=90"`
	Lng float64 `json:"lng" binding:"min=-180,max=180"`
}

func (h H) Workplace(c *gin.Context) {
	var in struct {
		position
		Radius int    `json:"radius" binding:"min=0,max=5000"`
		Start  string `json:"work_start" binding:"omitempty,len=5"`
		End    string `json:"work_end" binding:"omitempty,len=5"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "lokasi atau jam kerja tidak valid")
		return
	}
	_, err := h.FB.Store.Collection(models.ColCafes).Doc(middleware.User(c).CafeID).Update(c, []firestore.Update{
		{Path: "lat", Value: in.Lat}, {Path: "lng", Value: in.Lng}, {Path: "radius", Value: in.Radius},
		{Path: "work_start", Value: in.Start}, {Path: "work_end", Value: in.End},
	})
	done(c, err)
}

// Clock: /pos/attendance/in dan /out. Lokasi dikirim klien, jadi ini pencegah salah absen, bukan anti-pemalsuan.
func (h H) Clock(c *gin.Context) {
	var in position
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "lokasi tidak terbaca, izinkan akses lokasi")
		return
	}
	u, cafe, action := middleware.User(c), c.MustGet("cafe").(models.Cafe), c.Param("action")
	if cafe.Radius > 0 && distance(in.Lat, in.Lng, cafe.Lat, cafe.Lng) > float64(cafe.Radius) {
		fail(c, http.StatusForbidden, "Anda berada di luar area cafe")
		return
	}
	wib := time.FixedZone("WIB", 7*3600)
	now := time.Now()
	day, clock := now.In(wib).Format("2006-01-02"), now.In(wib).Format("15:04")
	workStart, workEnd := cafe.WorkStart, cafe.WorkEnd
	if s, err := h.FB.Store.Collection(colSchedule).Doc(u.CafeID + "_" + u.UID + "_" + day).Get(c); err == nil {
		var e scheduleEntry
		if s.DataTo(&e) == nil {
			workStart, workEnd = e.Start, e.End // terjadwal: jam shift menggantikan jam umum; libur = tanpa batas
		}
	}
	ref := h.FB.Store.Collection(colAttendance).Doc(u.UID + "_" + day)
	err := h.FB.Store.RunTransaction(c, func(_ context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(ref)
		if status.Code(err) == codes.NotFound {
			if action != "in" {
				return errors.New("Anda belum absen masuk hari ini")
			}
			return tx.Create(ref, attendance{CafeID: u.CafeID, UserUID: u.UID, UserName: u.Name, Date: day,
				In: now, Late: workStart != "" && clock > workStart})
		}
		var a attendance
		if err != nil || snap.DataTo(&a) != nil {
			return errors.New("data absensi tidak terbaca")
		}
		if action == "in" || a.Out != nil {
			return errors.New("Anda sudah absen hari ini")
		}
		overtime := 0
		if end, err := time.ParseInLocation("2006-01-02 15:04", day+" "+workEnd, wib); err == nil && workEnd != "" && now.After(end) {
			overtime = int(now.Sub(end).Minutes())
		}
		return tx.Update(ref, []firestore.Update{{Path: "check_out", Value: now},
			{Path: "overtime_minutes", Value: overtime}, {Path: "worked_minutes", Value: int(now.Sub(a.In).Minutes())}})
	})
	if err != nil {
		fail(c, http.StatusConflict, err.Error())
		return
	}
	c.Status(http.StatusNoContent)
}

// Attendance: kasir melihat miliknya, owner melihat seluruh cafe (31 hari terakhir).
func (h H) Attendance(c *gin.Context) {
	u := middleware.User(c)
	docs, err := h.FB.Store.Collection(colAttendance).Where("cafe_id", "==", u.CafeID).Documents(c).GetAll()
	if err != nil {
		fail(c, http.StatusInternalServerError, "gagal memuat absensi")
		return
	}
	from := time.Now().In(time.FixedZone("WIB", 7*3600)).AddDate(0, 0, -31).Format("2006-01-02")
	list := []attendance{}
	for _, a := range decode[attendance](docs) {
		if a.Date >= from && (u.Role == models.RoleOwner || a.UserUID == u.UID) {
			list = append(list, a)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].In.After(list[j].In) })
	c.JSON(http.StatusOK, list)
}
