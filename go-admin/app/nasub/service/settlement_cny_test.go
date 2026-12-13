package service

import (
	"context"
	"testing"
	"time"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/channels"
	"go-admin/app/nasub/service/dto"
)

func TestSettlementFreezesEachCurrencyAndTheChosenExchangeRate(t *testing.T) {
	db := familyDB(t)
	s := Suppliers{}
	s.Orm = db
	ctx := context.Background()
	admin := channels.Caller{UserID: 1, AllData: true}
	seedFamilyUser(t, db, 701, "supplier", 1)
	seedFamilyProfile(t, db, 701, models.LevelSupplier)
	now := time.Now().UTC()
	q := models.SettleBill{OwnerUserId: 701, SupplyId: 7, BillDate: now.Format(pricingDate), WindowEnd: now.Unix(), Status: models.BillUnsettled, FaceUsd: 100, PayableUsd: 7, PayableCNY: 56}
	if err := db.Create(&q).Error; err != nil {
		t.Fatal(err)
	}
	usd := 7.0
	detail := models.SettleBillChannel{BillId: q.Id, ChannelId: 11, FaceUsd: 100, ModelPayableUsd: &usd, PayableCNY: 56}
	if err := db.Create(&detail).Error; err != nil {
		t.Fatal(err)
	}
	var page dto.SettleBillsResp
	if err := s.SettleItems(ctx, admin, 701, dto.SettleItemsReq{}, &page); err != nil || len(page.Bills) != 1 || page.PayableCNYTotal != 56 || page.PayableTotal != 7 || page.Bills[0].PayableCNY != 56 {
		t.Fatalf("bill page=%+v err=%v", page, err)
	}
	var lines []dto.SettleBillChannelRow
	if err := s.SettleBillChannels(ctx, admin, 701, q.Id, &lines); err != nil || len(lines) != 1 || lines[0].PayableCNY != 56 || lines[0].PayableUsd != 7 {
		t.Fatalf("channel detail=%+v err=%v", lines, err)
	}
	req := dto.SettlementReq{Id: 701, BillIds: []int{q.Id}, AmountUsd: 9}
	if err := s.RecordSettlement(ctx, admin, req, 1, "finance"); err == nil {
		t.Fatal("missing FX accepted")
	}
	req.ExchangeRate = 7
	if err := s.RecordSettlement(ctx, admin, req, 1, "finance"); err != nil {
		t.Fatal(err)
	}
	var rows []dto.SettlementAllRow
	var count int64
	if _, err := s.ListAllSettlements(ctx, admin, dto.SettlementsAllGetPageReq{}, &rows, &count); err != nil || len(rows) != 1 || rows[0].SettleCNY != 56 || rows[0].SettleUsd != 7 || rows[0].AmountUsd != 9 ||
		rows[0].ExchangeRate != 7 || len(rows[0].Items) != 1 || rows[0].Items[0].PayableCNY != 56 {
		t.Fatalf("settlements: %+v %v", rows, err)
	}
	var st dto.Statement
	if err := s.Statement(ctx, admin, 701, now.Add(-time.Hour).Unix(), now.Add(time.Hour).Unix(), &st); err != nil || st.PeriodPayableCNY != 56 || st.PeriodPayableUsd != 7 ||
		st.SettledUsd != 100 || st.SettledPayableUSD != 7 || st.SettledPayableCNY != 56 || st.PeriodSettledUsd != 9 || len(st.Payments) != 1 || st.Payments[0].SettleCNY != 56 {
		t.Fatalf("statement=%+v err=%v", st, err)
	}
}
