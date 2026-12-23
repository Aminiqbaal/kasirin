package handlers

import (
	"context"
	"errors"
	"net/http"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"kasirin-backend/internal/middleware"
	"kasirin-backend/internal/models"
)

// CreateWalkIn mencatat pesanan dari kasir. Harga dihitung server.
// Tunai/debit langsung lunas; QRIS menunggu konfirmasi kasir.
func (h H) CreateWalkIn(c *gin.Context) {
	var in struct {
		Table    string `json:"table" binding:"omitempty,alphanum,max=10"`
		Method   string `json:"payment_method" binding:"required,oneof=qris tunai debit online split"`
		Discount int64  `json:"discount" binding:"min=0"`
		Cash     int64  `json:"cash_received" binding:"min=0"`
		Phone    string `json:"customer_phone" binding:"omitempty,number,min=8,max=15"`
		Redeem   int64  `json:"redeem_points" binding:"min=0,max=1000000"`
		Key      string `json:"request_id" binding:"omitempty,alphanum,max=40"`
		Voucher  string `json:"voucher" binding:"max=20"`
		Payments []models.Payment `json:"payments" binding:"omitempty,max=4,dive"`
		RewardID string `json:"reward_id" binding:"omitempty,alphanum"`
		Channel  string `json:"channel" binding:"omitempty,oneof=gofood grabfood shopeefood"`
		Ref      string `json:"channel_ref" binding:"max=40"`
		Items    []struct {
			MenuID string `json:"menu_id" binding:"required,alphanum"`
			Qty    int    `json:"qty" binding:"min=1,max=100"`
			Note   string `json:"note" binding:"max=150"`
			Variant string `json:"variant" binding:"max=30"`
			Serials []string `json:"serials" binding:"max=100,dive,max=40"`
			Price int64 `json:"price" binding:"min=0,max=100000000"`
			DiscountPct int `json:"discount_pct" binding:"min=0,max=100"`
			Unit string `json:"unit" binding:"max=20"`
		} `json:"items" binding:"required,min=1,max=50,dive"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "pesanan tidak valid")
		return
	}
	if in.Discount > 0 && denied(c, "diskon") {
		fail(c, http.StatusForbidden, "Anda tidak diizinkan memberi diskon")
		return
	}
	if (in.Channel != "") != (in.Method == "online") {
		fail(c, http.StatusBadRequest, "pilih platform ojek online")
		return
	}
	cafeID := middleware.User(c).CafeID
	db := h.FB.Store
	ref := db.Collection(models.ColOrders).NewDoc()
	if in.Key != "" {
		ref = db.Collection(models.ColOrders).Doc(cafeID + in.Key)
	}
	var order models.Order
	fresh := false

	err := db.RunTransaction(c, func(_ context.Context, tx *firestore.Transaction) error {
		if snap, err := tx.Get(ref); err == nil {
			return snap.DataTo(&order) // sudah tersimpan sebelumnya
		} else if status.Code(err) != codes.NotFound {
			return err
		}
		fresh = true
		now := time.Now()
		order = models.Order{ID: ref.ID, CafeID: cafeID, TableNumber: in.Table, PaymentMethod: in.Method,
			PaymentStatus: "unpaid", Status: "menunggu_pembayaran", Source: "kasir", CreatedAt: now}
		table := db.Collection(models.ColTables).Doc(cafeID + "_" + in.Table)
		if in.Table != "" {
			if _, err := tx.Get(table); err != nil {
				return errors.New("meja tidak ditemukan")
			}
		}
		soldSerials, seenSerial := []*firestore.DocumentRef{}, map[string]bool{}
		prices := map[string]int64{}
		if target := priceTarget(in.Channel, in.Phone != ""); target != "" {
			if snap, err := tx.Get(h.FB.Store.Collection(colPriceLists).Doc(cafeID + "_" + target)); err == nil {
				var pl priceList
				if snap.DataTo(&pl) == nil {
					prices = pl.Prices
				}
			}
		}
		for _, it := range in.Items {
			snap, err := tx.Get(db.Collection(models.ColMenus).Doc(it.MenuID))
			if err != nil {
				return errors.New("menu tidak ditemukan")
			}
			var m models.Menu
			if err := snap.DataTo(&m); err != nil || m.CafeID != cafeID || !m.Available {
				return errors.New("menu tidak tersedia")
			}
			label, price, err := pickVariant(m, it.Variant)
			if err != nil {
				return err
			}
			if m.TrackSerial {
				if len(it.Serials) != it.Qty {
					return errors.New("isi nomor seri untuk setiap unit " + m.Name)
				}
				for _, sn := range it.Serials {
					key := it.MenuID + "_" + sn
					if !serialPattern.MatchString(sn) || seenSerial[key] {
						return errors.New("nomor seri tidak valid atau kembar: " + sn)
					}
					seenSerial[key] = true
					sref := h.FB.Store.Collection(colSerials).Doc(cafeID + "_" + key)
					ss, err := tx.Get(sref)
					var sv serial
					if err != nil || ss.DataTo(&sv) != nil || sv.Status != "tersedia" {
						return errors.New("nomor seri " + sn + " tidak tersedia")
					}
					soldSerials = append(soldSerials, sref)
				}
			} else if len(it.Serials) > 0 {
				return errors.New(m.Name + " tidak memakai nomor seri")
			}
			baseQ := 0
			if it.Unit != "" {
				var uerr error
				if price, baseQ, uerr = applyUnit(m, it.Unit, price, it.Qty); uerr != nil {
					return uerr
				}
			} else {
				price = applyPrice(prices, it.MenuID, m.Price, price)
			}
			listPrice := int64(0)
			if it.Price > 0 {
				if denied(c, "harga") {
					return errors.New("Anda tidak diizinkan mengubah harga")
				}
				listPrice, price = price, it.Price
			}
			disc := int64(0)
			if it.DiscountPct > 0 {
				if denied(c, "diskon") {
					return errors.New("Anda tidak diizinkan memberi diskon")
				}
				disc = lineDiscount(price, it.Qty, it.DiscountPct)
			}
			order.Items = append(order.Items, models.OrderItem{MenuID: it.MenuID, Name: label, Price: price, Qty: it.Qty, Note: it.Note,
				Serials: it.Serials, ListPrice: listPrice, Discount: disc, Unit: it.Unit, BaseQty: baseQ})
			order.Total += price*int64(it.Qty) - disc
		}
		if in.Redeem > 0 && (in.Phone == "" || in.Method == "qris") {
			return errors.New("tukar poin hanya untuk member yang membayar tunai atau debit")
		}
		var award func(int64) (int64, error)
		rewardOff, rewardPts := int64(0), int64(0)
		if in.RewardID != "" {
			if in.Phone == "" || in.Method == "qris" {
				return errors.New("hadiah hanya untuk member yang membayar tunai atau debit")
			}
			rs, err := tx.Get(h.FB.Store.Collection(colRewards).Doc(in.RewardID))
			var rw reward
			if err != nil || rs.DataTo(&rw) != nil || rw.CafeID != cafeID || !rw.Active {
				return errors.New("hadiah tidak tersedia")
			}
			off, err := rewardValue(rw, order.Items)
			if err != nil {
				return err
			}
			rewardOff, rewardPts = off, rw.Points
		}
		if in.Phone != "" {
			var err error
			if award, err = h.loyalty(tx, cafeID, in.Phone, in.Redeem+rewardPts); err != nil {
				return err
			}
			order.CustomerPhone = in.Phone
		}
		name, off, usePromo, err := h.promoTx(tx, cafeID, in.Voucher, order.Items, order.Total, in.Phone)
		if err != nil {
			return err
		}
		order.Promo, order.PromoOff = name, off
		discount := in.Discount + off + rewardOff + in.Redeem*pointValue
		if discount >= order.Total {
			return errors.New("diskon melebihi total")
		}
		order.Discount = discount
		order.Total -= discount
		cafe := c.MustGet("cafe").(models.Cafe)
		if in.Channel == "" {
			applyCharges(&order, cafe)
		} else { // harga platform: tanpa pajak/layanan kafe, komisi dicatat
			fee := map[string]int64{"gofood": cafe.GofoodFee, "grabfood": cafe.GrabfoodFee, "shopeefood": cafe.ShopeefoodFee}[in.Channel]
			order.Channel, order.ChannelRef, order.Commission = in.Channel, in.Ref, order.Total*fee/100
		}
		if in.Method == "split" {
			credit, err := validateSplit(order.Total, in.Payments, in.Phone != "")
			if err != nil {
				return err
			}
			order.Payments, order.Credit = in.Payments, credit
		}
		tableStatus := "menunggu_pembayaran"
		if in.Method != "qris" {
			if in.Method == "tunai" {
				if in.Cash < order.Total {
					return errors.New("uang diterima kurang")
				}
				order.CashReceived = in.Cash
			}
			order.PaymentStatus, order.Status, order.PaidAt = "paid", "diproses", &now
			order.PaidBy = middleware.User(c).UID
			tableStatus = "terisi"
		}
		sale, fifo, err := h.stockSaleCost(tx, cafeID, ref.ID, order.Items, true)
		if err != nil {
			return err
		}
		if order.PaymentStatus == "paid" {
			order.FifoCost = fifo
			if award != nil {
				pts, err := award(order.Total)
				if err != nil {
					return err
				}
				order.Points = pts
			}
			if err := sale(); err != nil {
				return err
			}
		}
		for _, sref := range soldSerials {
			if err := tx.Update(sref, []firestore.Update{{Path: "status", Value: "terjual"}, {Path: "order_id", Value: ref.ID}, {Path: "sold_at", Value: time.Now()}}); err != nil {
				return err
			}
		}
		if order.Credit > 0 {
			if err := tx.Update(h.customerRef(cafeID, in.Phone), []firestore.Update{{Path: "debt", Value: firestore.Increment(order.Credit)}}); err != nil {
				return err
			}
		}
		if err := usePromo(); err != nil {
			return err
		}
		if err := tx.Create(ref, order); err != nil {
			return err
		}
		if in.Table == "" {
			return nil
		}
		return tx.Update(table, []firestore.Update{{Path: "status", Value: tableStatus}, {Path: "current_order_id", Value: ref.ID}})
	})
	if err != nil {
		fail(c, http.StatusConflict, "pesanan gagal: "+err.Error())
		return
	}
	if fresh && order.PaymentStatus == "paid" {
		h.fireWebhook(c, cafeID, "order.paid", gin.H{"order_id": order.ID, "total": order.Total})
	}
	c.JSON(http.StatusCreated, order)
}
