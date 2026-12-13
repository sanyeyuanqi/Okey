package channels

import (
	"context"
	"encoding/json"
	"testing"

	"go-admin/app/nasub/models"
)

func TestChannelCategoryFilterUsesCapturedFormatAndScopedLegacyIntake(t *testing.T) {
	env := seedSubmission(t, false)
	if err := env.db.AutoMigrate(&models.RequestLog{}, &models.SettleBillChannel{}); err != nil {
		t.Fatal(err)
	}
	for _, batch := range []struct {
		id, owner, intake int
		spec              string
	}{
		{51, 8, 3, `{"type":14,"upload_category":"azure_claude","upload_platform_id":7}`},
		{52, 8, 3, `{"type":3,"upload_category":"azure"}`},
		{53, 8, models.ChannelTypeAzureClaude, `{"type":14}`},
		{54, 9, models.ChannelTypeAzureClaude, `{}`},
	} {
		if err := env.db.Create(&models.Supply{Id: batch.id, OwnerUserId: batch.owner, Type: batch.intake}).Error; err != nil {
			t.Fatal(err)
		}
		if err := env.db.Create(&models.Channel{Id: batch.id * 10, SupplyId: &batch.id, OwnerUserId: batch.owner, Spec: json.RawMessage(batch.spec)}).Error; err != nil {
			t.Fatal(err)
		}
	}
	caller := Caller{Supplier: true, UserID: 8}
	ctx := context.Background()
	svc := Service{}
	for _, flat := range []bool{false, true} {
		page, err := svc.ListPage(ctx, caller, ListQuery{CategoryCode: "azure_claude", FlatView: flat})
		if err != nil {
			t.Fatal(err)
		}
		if page.Count != 2 || page.Usage.Count != 2 || len(page.List) != 2 || page.List[0].ID != 530 || page.List[1].ID != 510 ||
			page.List[0].CategoryCode != "azure_claude" || page.List[1].CategoryCode != "azure_claude" || page.List[1].PlatformID != 7 {
			t.Fatalf("flat=%t: count %d, rows %+v", flat, page.Count, page.List)
		}
		page, err = svc.ListPage(ctx, caller, ListQuery{CategoryCode: "azure_gpt", FlatView: flat})
		if err != nil || page.Count != 1 || page.List[0].CategoryCode != "azure_gpt" {
			t.Fatalf("alias flat=%t: %+v, %v", flat, page, err)
		}
	}
	q := SuppliesQuery{CategoryCode: "azure_claude", Grouped: true}
	batches, count, err := svc.ListSupplies(ctx, caller, q)
	if err != nil || count != 2 || len(batches) != 2 || batches[0].ID != 53 || batches[1].ID != 51 ||
		batches[0].CategoryCode != "azure_claude" || batches[1].PlatformID != 7 {
		t.Fatalf("batches %+v, %v", batches, err)
	}
	summary, err := svc.PopulateGroupedSupplies(ctx, caller, q, batches, "", "")
	if err != nil || summary.ChannelCount != 2 {
		t.Fatalf("summary %+v, %v", summary, err)
	}
}
