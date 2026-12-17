package handlers

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/gin-gonic/gin"

	"kasirin-backend/internal/middleware"
	"kasirin-backend/internal/models"
)

const (
	colHRProfiles = "hr_profiles"
	colHRSettings = "hr_settings"
	colContracts  = "contracts"
	colReviews    = "reviews"
)

type hrProfile struct {
	CafeID     string `firestore:"cafe_id" json:"-"`
	Department string `firestore:"department" json:"department" binding:"max=30"`
	Position   string `firestore:"position" json:"position" binding:"max=30"`
	Status     string `firestore:"status" json:"status" binding:"omitempty,oneof=tetap kontrak probation magang"`
	JoinDate   string `firestore:"join_date" json:"join_date" binding:"omitempty,datetime=2006-01-02"`
	Phone      string `firestore:"phone" json:"phone" binding:"max=20"`
}

type contract struct {
	ID        string    `firestore:"id" json:"id"`
	CafeID    string    `firestore:"cafe_id" json:"-"`
	UserUID   string    `firestore:"user_uid" json:"user_uid" binding:"required"`
	UserName  string    `firestore:"user_name" json:"user_name"`
	Type      string    `firestore:"type" json:"type" binding:"oneof=PKWT PKWTT magang"`
	Start     string    `firestore:"start" json:"start" binding:"datetime=2006-01-02"`
	End       string    `firestore:"end" json:"end" binding:"omitempty,datetime=2006-01-02"`
	Salary    int64     `firestore:"salary" json:"salary" binding:"min=0"`
	Notes     string    `firestore:"notes" json:"notes" binding:"max=200"`
	Status    string    `firestore:"status" json:"status"` // aktif | berakhir
	CreatedAt time.Time `firestore:"created_at" json:"created_at"`
}

type review struct {
	CafeID       string  `firestore:"cafe_id" json:"-"`
	UserUID      string  `firestore:"user_uid" json:"user_uid" binding:"required"`
	UserName     string  `firestore:"user_name" json:"user_name"`
	Period       string  `firestore:"period" json:"period" binding:"datetime=2006-01"`
	Reviewer     string  `firestore:"reviewer" json:"reviewer"`
	Discipline   int     `firestore:"discipline" json:"discipline" binding:"min=1,max=5"`
	Teamwork     int     `firestore:"teamwork" json:"teamwork" binding:"min=1,max=5"`
	Speed        int     `firestore:"speed" json:"speed" binding:"min=1,max=5"`
	Service      int     `firestore:"service" json:"service" binding:"min=1,max=5"`
	Comment      string  `firestore:"comment" json:"comment" binding:"max=300"`
	Transactions int     `firestore:"transactions" json:"transactions"`
	Revenue      int64   `firestore:"revenue" json:"revenue"`
	Present      int     `firestore:"present_days" json:"present_days"`
	Late         int     `firestore:"late_count" json:"late_count"`
	OvertimeMin  int     `firestore:"overtime_minutes" json:"overtime_minutes"`
	Average      float64 `firestore:"average" json:"average"`
}

// validateContract: PKWTT (tetap) tanpa tanggal berakhir; PKWT dan magang wajib punya tanggal berakhir setelah tanggal mulai.
func validateContract(kind, start, end string) error {
	if kind == "PKWTT" {
		if end != "" {
			return errors.New("kontrak tetap tidak punya tanggal berakhir")
		}
		return nil
	}
	if end == "" || end < start {
		return errors.New("tanggal berakhir wajib diisi dan tidak boleh sebelum tanggal mulai")
	}
	return nil
}

// performanceMetrics merangkum kerja nyata seorang karyawan dalam satu bulan (WIB) dari transaksi dan absensi.
func performanceMetrics(orders []models.Order, att []attendance, uid, month string) (tx int, revenue int64, present, late, overtime int) {
	for _, o := range orders {
		if o.PaidBy == uid && o.PaymentStatus == "paid" && o.Status != "batal" && o.PaidAt != nil &&
			o.PaidAt.In(wibZone).Format("2006-01") == month {
			tx++
			revenue += o.Total
		}
	}
	for _, a := range att {
		if a.UserUID == uid && len(a.Date) >= 7 && a.Date[:7] == month {
			present++
			if a.Late {
				late++
			}
			overtime += a.Overtime
		}
	}
	return
}

func (h H) hrLists(c *gin.Context, cafeID string) (departments, positions []string) {
	departments, positions = []string{"Kasir", "Dapur", "Pelayan"}, []string{"Kasir", "Barista", "Koki", "Supervisor"}
	snap, err := h.FB.Store.Collection(colHRSettings).Doc(cafeID).Get(c)
	var s struct {
		Departments []string `firestore:"departments"`
		Positions   []string `firestore:"positions"`
	}
	if err == nil && snap.DataTo(&s) == nil {
		return s.Departments, s.Positions
	}
	return
}

func (h H) HRData(c *gin.Context) {
	cafeID := middleware.User(c).CafeID
	db := h.FB.Store
	users, e1 := db.Collection(models.ColUsers).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	profs, e2 := db.Collection(colHRProfiles).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	cons, e3 := db.Collection(colContracts).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	revs, e4 := db.Collection(colReviews).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	if e1 != nil || e2 != nil || e3 != nil || e4 != nil {
		fail(c, http.StatusInternalServerError, "gagal memuat data karyawan")
		return
	}
	byUID := map[string]hrProfile{}
	for _, d := range profs {
		var p hrProfile
		if d.DataTo(&p) == nil {
			byUID[d.Ref.ID] = p
		}
	}
	staff := []gin.H{}
	for _, u := range decode[models.User](users) {
		if u.Role == models.RoleKasir {
			staff = append(staff, gin.H{"uid": u.UID, "name": u.Name, "active": u.Active, "profile": byUID[u.UID]})
		}
	}
	list := decode[contract](cons)
	sort.Slice(list, func(i, j int) bool { return list[i].Start > list[j].Start })
	soon := time.Now().In(wibZone).AddDate(0, 0, 30).Format("2006-01-02")
	today := time.Now().In(wibZone).Format("2006-01-02")
	alerts := []contract{}
	for _, k := range list {
		if k.Status == "aktif" && k.End != "" && k.End <= soon {
			alerts = append(alerts, k)
		}
	}
	reviews := decode[review](revs)
	sort.Slice(reviews, func(i, j int) bool { return reviews[i].Period > reviews[j].Period })
	deps, pos := h.hrLists(c, cafeID)
	c.JSON(http.StatusOK, gin.H{"staff": staff, "contracts": list, "alerts": alerts, "today": today,
		"reviews": reviews[:min(len(reviews), 60)], "departments": deps, "positions": pos})
}

func (h H) SaveHRProfile(c *gin.Context) {
	var in hrProfile
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "data karyawan tidak valid")
		return
	}
	ref, ok := h.ownKasir(c)
	if !ok {
		return
	}
	in.CafeID = middleware.User(c).CafeID
	_, err := h.FB.Store.Collection(colHRProfiles).Doc(ref.ID).Set(c, in)
	done(c, err)
}

func (h H) SaveHRLists(c *gin.Context) {
	var in struct {
		Departments []string `json:"departments" binding:"max=20,dive,max=30"`
		Positions   []string `json:"positions" binding:"max=20,dive,max=30"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "maksimal 20 nama, tiap nama 30 huruf")
		return
	}
	_, err := h.FB.Store.Collection(colHRSettings).Doc(middleware.User(c).CafeID).Set(c, map[string]interface{}{
		"departments": in.Departments, "positions": in.Positions})
	done(c, err)
}

// SaveContract membuat kontrak baru dan mengakhiri kontrak aktif sebelumnya milik karyawan yang sama.
func (h H) SaveContract(c *gin.Context) {
	var in contract
	if c.ShouldBindJSON(&in) != nil || validateContract(in.Type, in.Start, in.End) != nil {
		fail(c, http.StatusBadRequest, "periksa jenis kontrak dan tanggalnya")
		return
	}
	u, db := middleware.User(c), h.FB.Store
	us, err := db.Collection(models.ColUsers).Doc(in.UserUID).Get(c)
	var staff models.User
	if err != nil || us.DataTo(&staff) != nil || staff.CafeID != u.CafeID || staff.Role != models.RoleKasir {
		fail(c, http.StatusNotFound, "karyawan tidak ditemukan")
		return
	}
	ref := db.Collection(colContracts).NewDoc()
	err = db.RunTransaction(c, func(_ context.Context, tx *firestore.Transaction) error {
		old, err := tx.Documents(db.Collection(colContracts).Where("cafe_id", "==", u.CafeID).Where("user_uid", "==", in.UserUID)).GetAll()
		if err != nil {
			return err
		}
		for _, d := range old {
			if d.Data()["status"] == "aktif" {
				if err := tx.Update(d.Ref, []firestore.Update{{Path: "status", Value: "berakhir"}}); err != nil {
					return err
				}
			}
		}
		in.ID, in.CafeID, in.UserName, in.Status, in.CreatedAt = ref.ID, u.CafeID, staff.Name, "aktif", time.Now()
		return tx.Create(ref, in)
	})
	done(c, err)
}

func (h H) EndContract(c *gin.Context) {
	ref := h.FB.Store.Collection(colContracts).Doc(c.Param("id"))
	snap, err := ref.Get(c)
	if err != nil || snap.Data()["cafe_id"] != middleware.User(c).CafeID {
		fail(c, http.StatusNotFound, "kontrak tidak ditemukan")
		return
	}
	_, err = ref.Update(c, []firestore.Update{{Path: "status", Value: "berakhir"}})
	done(c, err)
}

// SaveReview menyimpan penilaian bulanan; angka transaksi dan absensi diambil otomatis dari data nyata.
func (h H) SaveReview(c *gin.Context) {
	var in review
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "isi bulan dan keempat nilai (1-5)")
		return
	}
	u, db := middleware.User(c), h.FB.Store
	us, err := db.Collection(models.ColUsers).Doc(in.UserUID).Get(c)
	var staff models.User
	if err != nil || us.DataTo(&staff) != nil || staff.CafeID != u.CafeID || staff.Role != models.RoleKasir {
		fail(c, http.StatusNotFound, "karyawan tidak ditemukan")
		return
	}
	orders, e1 := db.Collection(models.ColOrders).Where("cafe_id", "==", u.CafeID).Where("paid_by", "==", in.UserUID).Documents(c).GetAll()
	att, e2 := db.Collection(colAttendance).Where("cafe_id", "==", u.CafeID).Where("user_uid", "==", in.UserUID).Documents(c).GetAll()
	if e1 != nil || e2 != nil {
		fail(c, http.StatusInternalServerError, "gagal membaca data kerja")
		return
	}
	in.CafeID, in.UserName, in.Reviewer = u.CafeID, staff.Name, u.Name
	in.Transactions, in.Revenue, in.Present, in.Late, in.OvertimeMin =
		performanceMetrics(decode[models.Order](orders), decode[attendance](att), in.UserUID, in.Period)
	in.Average = float64(in.Discipline+in.Teamwork+in.Speed+in.Service) / 4
	_, err = db.Collection(colReviews).Doc(u.CafeID+"_"+in.UserUID+"_"+in.Period).Set(c, in)
	done(c, err)
}

// MyHR: karyawan melihat profil, kontrak aktif, dan penilaian miliknya sendiri.
func (h H) MyHR(c *gin.Context) {
	u, db := middleware.User(c), h.FB.Store
	var profile hrProfile
	if s, err := db.Collection(colHRProfiles).Doc(u.UID).Get(c); err == nil {
		_ = s.DataTo(&profile)
	}
	cons, e1 := db.Collection(colContracts).Where("cafe_id", "==", u.CafeID).Where("user_uid", "==", u.UID).Documents(c).GetAll()
	revs, e2 := db.Collection(colReviews).Where("cafe_id", "==", u.CafeID).Where("user_uid", "==", u.UID).Documents(c).GetAll()
	if e1 != nil || e2 != nil {
		fail(c, http.StatusInternalServerError, "gagal memuat data")
		return
	}
	var active *contract
	for _, k := range decode[contract](cons) {
		if k.Status == "aktif" {
			active = &k
		}
	}
	list := decode[review](revs)
	sort.Slice(list, func(i, j int) bool { return list[i].Period > list[j].Period })
	c.JSON(http.StatusOK, gin.H{"profile": profile, "contract": active, "reviews": list[:min(len(list), 12)]})
}
