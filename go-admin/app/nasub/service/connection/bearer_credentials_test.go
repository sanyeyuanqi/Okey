package connection

import (
	"bytes"
	"context"
	"testing"

	"go-admin/app/nasub/models"
)

func TestPoolBearerRoundTripAndSwitch(t *testing.T) {
	db, box := newTestDB(t), newTestBox(t, 0x2a)
	const token = "opaque:token"
	id, m := mergeSave(t, db, box, 0, Input{Name: "standard", BaseURL: "https://remote.example", AuthMode: AuthBearer, PAT: token})
	if m.Config.NewAPIUser != 1 || m.Config.LoginMode {
		t.Fatal("unexpected initial bearer configuration")
	}
	var saved models.Pool
	if err := db.First(&saved, id).Error; err != nil {
		t.Fatal(err)
	}
	plain, err := Decrypt(box, saved)
	if err != nil || plain.AuthMode != AuthBearer || plain.LoginMode || plain.PAT != token || bytes.Contains(saved.Pat, []byte(token)) {
		t.Fatal("bearer credential did not round-trip as an encrypted opaque token")
	}
	if LoginModePoolIDs(context.Background(), db, box)[id] {
		t.Fatal("bearer token misclassified as login credentials")
	}

	newUser := 4
	_, edited := mergeSave(t, db, box, id, Input{AuthMode: AuthBearer, NewAPIUser: &newUser})
	if edited.Config.NewAPIUser != newUser || edited.Config.PAT != token || !edited.Reconnect {
		t.Fatal("editing the upstream user must keep the token and reset cached identity")
	}
	for _, request := range []Input{
		{AuthMode: AuthLogin},
		{AuthMode: "unsupported", PAT: "other"},
		{AuthMode: AuthBearer, PAT: "Bearer double-prefix"},
		{AuthMode: AuthBearer, PAT: "line\nbreak"},
		{AuthMode: AuthBearer, NewAPIUser: new(int)},
		{AuthMode: AuthLegacyToken, PAT: token},
		{AuthMode: AuthLogin, PAT: "user:pass", NewAPIUser: &newUser},
	} {
		_, err := Merge(db, box, id, request)
		statusErr(t, err, 400)
	}
	if err := db.Model(&models.Pool{}).Where("id = ?", id).
		Updates(map[string]any{"login_session": []byte{1}, "service_identity": "old"}).Error; err != nil {
		t.Fatal(err)
	}
	_, switched := mergeSave(t, db, box, id, Input{AuthMode: AuthLogin, PAT: "account:password"})
	if switched.Config.NewAPIUser != 0 || !switched.Config.LoginMode || !switched.Reconnect {
		t.Fatal("bearer to login did not reset the upstream identity")
	}
	var after models.Pool
	if err := db.First(&after, id).Error; err != nil || len(after.LoginSession) != 0 || after.ServiceIdentity != "" {
		t.Fatal("old upstream session/identity survived a change of authentication mode")
	}
}

func TestPoolLegacyTokenEditPreservesHeaderMode(t *testing.T) {
	db, box := newTestDB(t), newTestBox(t, 0x2a)
	row := models.Pool{Name: "old", BaseUrl: "https://old.example"}
	if err := db.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	mergeSave(t, db, box, int64(row.Id), Input{Name: "old-unconfigured"})
	sealed := box.NewAPI.Seal(field(int64(row.Id), colPAT), []byte("nap_old"))
	if err := db.Model(&row).Update("pat", sealed).Error; err != nil {
		t.Fatal(err)
	}
	id := int64(row.Id)
	_, m := mergeSave(t, db, box, id, Input{Name: "renamed", AuthMode: AuthLegacyToken})
	if m.Config.AuthMode != AuthLegacyToken || m.Config.LoginMode || m.Config.NewAPIUser != 0 || m.Reconnect {
		t.Fatal("renaming an old site changed how it connects")
	}
	var after models.Pool
	if err := db.First(&after, id).Error; err != nil || !bytes.Equal(after.Pat, sealed) {
		t.Fatal("unmodified legacy credentials were overwritten")
	}
	_, err := Merge(db, box, id, Input{AuthMode: AuthBearer})
	statusErr(t, err, 400)
	mergeSave(t, db, box, id, Input{AuthMode: AuthBearer, PAT: "new-token"})
}
