package audit

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"go-admin/app/nasub/models"
)

func TestAuditRedactsSecretsOnWriteAndWhenReadingOldRecords(t *testing.T) {
	db := newAuditPageDB(t)
	const query = "region=west&pass%77ord=hidden-a&apiKey=hidden-b&apiKey=hidden-c&x=sk-hidden-d"
	detail := Detail{
		"query": query, "http_status": 200,
		"events":      []map[string]string{{"access_token": "hidden-e", "private-key": "hidden-f"}},
		"oldPassword": "hidden-g", "key_changed": true, "request_id": uint64(9007199254740993),
	}
	if err := Write(context.Background(), db, Record{Action: "channel.edit", Detail: detail}); err != nil {
		t.Fatal(err)
	}
	if detail["query"] != query {
		t.Fatal("modified caller's data")
	}
	var saved models.AuditLog
	if err := db.First(&saved).Error; err != nil {
		t.Fatal(err)
	}
	check := func(raw []byte) {
		t.Helper()
		s := string(raw)
		if strings.Contains(s, "hidden-") || !strings.Contains(s, "region=west") ||
			!strings.Contains(s, "9007199254740993") || !strings.Contains(s, `"key_changed":true`) {
			t.Errorf("unexpected sanitized detail %s", s)
		}
	}
	check(saved.Detail)
	raw, _ := json.Marshal(detail)
	if err := db.Create(&models.AuditLog{Action: "channel.edit", Detail: raw}).Error; err != nil {
		t.Fatal(err)
	}
	rows, n, err := Page(db, PageQuery{Status: "200"})
	if err != nil || n != 2 || len(rows) != 2 {
		t.Fatalf("got %d rows: %v", n, err)
	}
	for _, row := range rows {
		check(row.Detail)
	}
	if strings.Contains(redactQuery("password=hidden-truncated%"), "hidden") {
		t.Error("malformed query exposed a value")
	}
}
