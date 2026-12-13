package channels

import (
	"context"
	"fmt"
	"testing"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/newapi"
)

func TestRetryBindsExistingUpstreamChannelToReservedID(t *testing.T) {
	t.Run("current", func(t *testing.T) { testRetryReservedID(t, false) })
	t.Run("legacy administrator prefix", func(t *testing.T) { testRetryReservedID(t, true) })
}

func testRetryReservedID(t *testing.T, legacy bool) {
	env := seedSubmission(t, false, models.Template{Name: "receiver", ChannelType: 1, Models: "a"})
	if err := env.db.Create(&models.TypeModels{ChannelType: 1, Models: "a"}).Error; err != nil {
		t.Fatal(err)
	}
	req := CreateRequest{Type: 1, CategoryCode: "openai_gpt", Key: "fixture-key", RequestId: "opaque-upload-id"}
	ctx := context.Background()
	env.home.failCreate = true
	if _, err := Create(ctx, env.db, 7, false, req); err == nil || env.channelCount(t) != 0 {
		t.Fatal("an unconfirmed upstream write must not expose a local channel")
	}
	var reservation models.ChannelUploadReservation
	if err := env.db.First(&reservation).Error; err != nil {
		t.Fatal(err)
	}
	name := env.home.pushed[0].Channel.Name
	if want := fmt.Sprintf("Okey-openai_gpt-%d", reservation.ChannelID); name != want {
		t.Fatalf("first upstream name = %q, want %q", name, want)
	}
	// The earlier timed-out POST becomes visible on the site after the request ends.
	// Set the original local label to a different date to model a next-day retry.
	originalLabel := "auto-20260101-120000-abcdef"
	if legacy {
		originalLabel = "Okey-" + originalLabel
		name = fmt.Sprintf("okey7-openai_gpt-%d", reservation.ChannelID)
	}
	if err := env.db.Model(&reservation).Update("label", originalLabel).Error; err != nil {
		t.Fatal(err)
	}
	env.home.rows = append(env.home.rows, newapi.ListedChannel{
		Channel: newapi.Channel{ID: 7001, Name: name, Type: 1}, Remark: reservation.Remark,
	})
	env.home.failCreate = false
	other := req
	other.RequestId, other.Label, other.Key = "new-request", originalLabel, "another-fixture-key"
	if _, err := Create(ctx, env.db, 7, false, other); !isStatus(err, 400) || !isUploadPrecheckError(err) || env.pushes() != 1 {
		t.Fatalf("another request claimed the interrupted upload's label: %v, posts %d", err, env.pushes())
	}
	result, err := Create(ctx, env.db, 7, false, req)
	if err != nil || len(result.Channels) != 1 || result.Channels[0].ID != reservation.ChannelID ||
		result.Label != originalLabel || env.pushes() != 1 {
		t.Fatalf("retry = %+v, err %v, posts %d", result, err, env.pushes())
	}
	var local models.Channel
	if err := env.db.First(&local, reservation.ChannelID).Error; err != nil || local.Name != name {
		t.Fatalf("recovered name = %q, want %q, err %v", local.Name, name, err)
	}
	var pending int64
	if err := env.db.Model(&models.ChannelUploadReservation{}).Count(&pending).Error; err != nil || pending != 0 {
		t.Fatalf("remaining reservations = %d, err %v", pending, err)
	}
}

type rejectedUpload struct{ *submissionAPI }

func (rejectedUpload) CreateChannel(context.Context, newapi.CreateRequest) ([]int, error) {
	return nil, &newapi.Rejected{Status: 400}
}

func TestConfirmedUploadRejectionReleasesFreshLabel(t *testing.T) {
	env := uploadJobEnv(t)
	req := CreateRequest{Type: 1, CategoryCode: "openai_gpt", Key: "sample", RequestId: "rejected-first", Label: "new label"}
	env.sites[0].API = rejectedUpload{env.home}
	if _, err := Create(t.Context(), env.db, 7, false, req); err == nil {
		t.Fatal("expected the site to refuse the first upload")
	}
	env.sites[0].API = env.home
	req.RequestId = "changed-request"
	if _, err := Create(t.Context(), env.db, 7, false, req); err != nil {
		t.Fatal(err)
	}
}

func TestSplitUploadNamesUseDistinctLocalIDsAcrossSites(t *testing.T) {
	env := seedSubmission(t, false,
		models.Template{Name: "home", ChannelType: 1, Models: "a"},
		models.Template{Name: "far", PoolId: 902, ChannelType: 1, Models: "a"},
	)
	req := CreateRequest{Type: 1, GroupID: env.group.Id, Mode: "batch", Key: "first-key\nsecond-key",
		Models: "a", Label: "local-only", RequestId: "split-upload"}
	result, err := Create(context.Background(), env.db, 7, false, req)
	if err != nil || len(result.Channels) != 4 {
		t.Fatalf("upload = %+v, err %v", result, err)
	}
	names := make(map[string]bool)
	for _, site := range []*submissionAPI{env.home, env.far} {
		for _, posted := range site.pushed {
			names[posted.Channel.Name] = true
		}
	}
	for _, child := range result.Channels {
		var local models.Channel
		if err := env.db.First(&local, child.ID).Error; err != nil {
			t.Fatal(err)
		}
		want := fmt.Sprintf("Okey-openai_gpt-%d", child.ID)
		if local.Name != want || !names[want] {
			t.Fatalf("local channel %d: stored %q, upstream contains %q = %t", child.ID, local.Name, want, names[want])
		}
		delete(names, want)
	}
}
