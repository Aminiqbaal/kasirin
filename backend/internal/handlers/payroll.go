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
	colProfiles = "payroll_profiles"
	colLeaves   = "leaves"
	colSlips    = "payslips"
)

type payProfile struct {
	CafeID       string `firestore:"cafe_id" json:"-"`
	Base         int64  `firestore:"base" json:"base" binding:"min=0"`
	Allowance    int64  `firestore:"allowance" json:"allowance" binding:"min=0"`
	Meal         int64  `firestore:"meal_per_day" json:"meal_per_day" binding:"min=0"`
	OvertimeRate int64  `firestore:"overtime_per_hour" json:"overtime_per_hour" binding:"min=0"`
	LatePenalty  int64  `firestore:"late_penalty" json:"late_penalty" binding:"min=0"`
	BPJS         int64  `firestore:"bpjs_percent" json:"bpjs_percent" binding:"min=0,max=100"` // dari gaji pokok + tunjangan
	Tax          int64  `firestore:"tax_percent" json:"tax_percent" binding:"min=0,max=100"`   // dari penghasilan bruto
}

type slipLine struct {
	Label  string `firestore:"label" json:"label"`
	Amount int64  `firestore:"amount" json:"amount"`
}

type slip struct {
	ID        string    `firestore:"id" json:"id"`
	CafeID    string    `firestore:"cafe_id" json:"-"`
	UserUID   string    `firestore:"user_uid" json:"user_uid"`
	UserName  string    `firestore:"user_name" json:"user_name"`
	Month     string    `firestore:"month" json:"month"`
	Present   int       `firestore:"present_days" json:"present_days"`
	Late      int       `firestore:"late_count" json:"late_count"`
	OvertimeM int       `firestore:"overtime_minutes" json:"overtime_minutes"`
	Unpaid    int       `firestore:"unpaid_days" json:"unpaid_days"`
	Gross     int64     `firestore:"gross" json:"gross"`
	Deduct    int64     `firestore:"deductions" json:"deductions"`
	Net       int64     `firestore:"net" json:"net"`
	Lines     []slipLine `firestore:"lines" json:"lines"`
	Status    string    `firestore:"status" json:"status"` // draft | dibayar
	CreatedAt time.Time `firestore:"created_at" json:"created_at"`
}

// computeSlip: rumus penggajian. Pajak di sini persentase tetap yang Anda tentukan, bukan tarif PPh 21 progresif.
func computeSlip(p payProfile, present, late, overtimeMin, unpaid int) slip {
	overtime := p.OvertimeRate * int64(overtimeMin) / 60
	meal := p.Meal * int64(present)
	gross := p.Base + p.Allowance + meal + overtime
	bpjs := (p.Base + p.Allowance) * p.BPJS / 100
	tax := gross * p.Tax / 100
	penalty := p.LatePenalty * int64(late)
	absent := p.Base / 26 * int64(unpaid)
	deduct := bpjs + tax + penalty + absent
	return slip{Present: present, Late: late, OvertimeM: overtimeMin, Unpaid: unpaid, Gross: gross, Deduct: deduct, Net: gross - deduct,
		Lines: []slipLine{{"Gaji pokok", p.Base}, {"Tunjangan", p.Allowance}, {"Uang makan", meal}, {"Lembur", overtime},
			{"Iuran BPJS", -bpjs}, {"Pajak", -tax}, {"Denda terlambat", -penalty}, {"Potongan izin", -absent}}}
}

func (h H) PayrollData(c *gin.Context) {
	cafeID := middleware.User(c).CafeID
	users, e1 := h.FB.Store.Collection(models.ColUsers).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	profs, e2 := h.FB.Store.Collection(colProfiles).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	if e1 != nil || e2 != nil {
		fail(c, http.StatusInternalServerError, "gagal memuat penggajian")
		return
	}
	byUID := map[string]payProfile{}
	for _, d := range profs {
		var p payProfile
		if d.DataTo(&p) == nil {
			byUID[d.Ref.ID] = p
		}
	}
	staff := []gin.H{}
	for _, u := range decode[models.User](users) {
		if u.Role == models.RoleKasir {
			staff = append(staff, gin.H{"uid": u.UID, "name": u.Name, "profile": byUID[u.UID]})
		}
	}
	slips, err := h.slipsFor(c, cafeID, "")
	if err != nil {
		fail(c, http.StatusInternalServerError, "gagal memuat slip")
		return
	}
	c.JSON(http.StatusOK, gin.H{"staff": staff, "slips": slips})
}

func (h H) slipsFor(c *gin.Context, cafeID, uid string) ([]slip, error) {
	docs, err := h.FB.Store.Collection(colSlips).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	list := []slip{}
	for _, s := range decode[slip](docs) {
		if uid == "" || s.UserUID == uid {
			list = append(list, s)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Month > list[j].Month })
	return list, err
}

func (h H) MySlips(c *gin.Context) {
	u := middleware.User(c)
	who := u.UID
	if u.Role == models.RoleOwner {
		who = ""
	}
	list, err := h.slipsFor(c, u.CafeID, who)
	if err != nil {
		fail(c, http.StatusInternalServerError, "gagal memuat slip")
		return
	}
	c.JSON(http.StatusOK, list)
}

func (h H) SaveProfile(c *gin.Context) {
	var in payProfile
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "komponen gaji tidak valid")
		return
	}
	ref, ok := h.ownKasir(c)
	if !ok {
		return
	}
	in.CafeID = middleware.User(c).CafeID
	_, err := h.FB.Store.Collection(colProfiles).Doc(ref.ID).Set(c, in)
	done(c, err)
}

// RunPayroll menghitung ulang slip bulan itu untuk semua kasir yang punya komponen gaji; slip yang sudah dibayar tidak disentuh.
func (h H) RunPayroll(c *gin.Context) {
	var in struct {
		Month string `json:"month" binding:"required,datetime=2006-01"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "bulan tidak valid (YYYY-MM)")
		return
	}
	cafeID, db := middleware.User(c).CafeID, h.FB.Store
	users, e1 := db.Collection(models.ColUsers).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	att, e2 := db.Collection(colAttendance).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	leaves, e3 := db.Collection(colLeaves).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	if e1 != nil || e2 != nil || e3 != nil {
		fail(c, http.StatusInternalServerError, "gagal membaca data")
		return
	}
	made := 0
	for _, u := range decode[models.User](users) {
		if u.Role != models.RoleKasir {
			continue
		}
		ps, err := db.Collection(colProfiles).Doc(u.UID).Get(c)
		var p payProfile
		if err != nil || ps.DataTo(&p) != nil {
			continue
		}
		present, late, ot, unpaid := 0, 0, 0, 0
		for _, a := range decode[attendance](att) {
			if a.UserUID == u.UID && len(a.Date) >= 7 && a.Date[:7] == in.Month {
				present++
				if a.Late {
					late++
				}
				ot += a.Overtime
			}
		}
		for _, l := range decode[leave](leaves) {
			if l.UserUID == u.UID && l.Type == "izin" && l.Status == "disetujui" && l.From[:7] == in.Month {
				unpaid += l.Days
			}
		}
		s := computeSlip(p, present, late, ot, unpaid)
		s.ID, s.CafeID, s.UserUID, s.UserName, s.Month, s.Status, s.CreatedAt = u.UID+"_"+in.Month, cafeID, u.UID, u.Name, in.Month, "draft", time.Now()
		ref := db.Collection(colSlips).Doc(s.ID)
		err = db.RunTransaction(c, func(_ context.Context, tx *firestore.Transaction) error {
			if old, err := tx.Get(ref); err == nil {
				var o slip
				if old.DataTo(&o) == nil && o.Status == "dibayar" {
					return nil
				}
			}
			return tx.Set(ref, s)
		})
		if err != nil {
			fail(c, http.StatusInternalServerError, "gagal menyimpan slip")
			return
		}
		made++
	}
	c.JSON(http.StatusOK, gin.H{"slips": made})
}

// PaySlip menandai gaji dibayar dan mencatatnya sebagai pengeluaran (masuk jurnal akuntansi).
func (h H) PaySlip(c *gin.Context) {
	u, db := middleware.User(c), h.FB.Store
	ref := db.Collection(colSlips).Doc(c.Param("id"))
	err := db.RunTransaction(c, func(_ context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(ref)
		var s slip
		if err != nil || snap.DataTo(&s) != nil || s.CafeID != u.CafeID {
			return errors.New("slip tidak ditemukan")
		}
		if s.Status == "dibayar" || s.Net <= 0 {
			return errors.New("slip sudah dibayar atau nilainya nol")
		}
		e := db.Collection(colFinance).NewDoc()
		if err := tx.Create(e, entry{ID: e.ID, CafeID: u.CafeID, Type: "pengeluaran", Category: "Gaji",
			Amount: s.Net, Note: s.UserName + " " + s.Month, CreatedBy: u.UID, CreatedAt: time.Now()}); err != nil {
			return err
		}
		return tx.Update(ref, []firestore.Update{{Path: "status", Value: "dibayar"}})
	})
	if err != nil {
		fail(c, http.StatusConflict, err.Error())
		return
	}
	c.Status(http.StatusNoContent)
}
