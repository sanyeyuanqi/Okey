package connection

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"testing"

	"go-admin/app/nasub/models"
)

func TestPoolCategoryRuleMergeAndPersist(t *testing.T) {
	db := newTestDB(t)
	box := newTestBox(t, 23)
	id, _ := mergeSave(t, db, box, 0, Input{Name: "test", BaseURL: "https://pool.example", PAT: "actor:example"})
	read := func() models.Pool {
		t.Helper()
		var row models.Pool
		if err := db.First(&row, id).Error; err != nil {
			t.Fatal(err)
		}
		return row
	}
	start := read()
	if !start.AcceptNew || start.AcceptedCategories != nil || start.IntakeConfigured || start.IntakeUpdatedAt != nil {
		t.Fatal("unexpected defaults")
	}
	save := func(in Input) {
		t.Helper()
		m, err := Merge(db, box, id, in)
		if err != nil {
			t.Fatal(err)
		}
		m.ActorName = "operator"
		if _, err := Save(context.Background(), db, box, m, 25); err != nil {
			t.Fatal(err)
		}
	}
	stale, err := Merge(db, box, id, Input{AcceptedCategories: json.RawMessage("[]")})
	if err != nil {
		t.Fatal(err)
	}
	save(Input{AcceptedCategories: json.RawMessage(`["azure_claude","openai","openai_gpt"]`)})
	row := read()
	if !slices.Equal(row.AcceptedCategories, []string{"azure_claude", "openai_gpt"}) || !row.IntakeConfigured || row.IntakeUpdatedAt == nil || row.IntakeUpdatedBy != "operator" {
		t.Fatalf("rule missing: %+v", row.AcceptedCategories)
	}
	if row.Version != start.Version || !bytes.Equal(row.Pat, start.Pat) {
		t.Fatal("rule-only save invalidated the upstream connection")
	}
	if _, err := Save(context.Background(), db, box, stale, 25); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale rule save: %v", err)
	}
	save(Input{Name: "renamed"})
	renamed := read()
	if !slices.Equal(renamed.AcceptedCategories, row.AcceptedCategories) || !row.IntakeUpdatedAt.Equal(*renamed.IntakeUpdatedAt) {
		t.Fatal("unrelated edit changed rules")
	}
	save(Input{AcceptedCategories: json.RawMessage("[]")})
	if none := read().AcceptedCategories; none == nil || len(none) != 0 {
		t.Fatal("explicit empty list lost")
	}
	save(Input{AcceptedCategories: json.RawMessage("null")})
	if all := read(); all.AcceptedCategories != nil || !all.IntakeConfigured {
		t.Fatal("explicit dynamic-all not preserved")
	}
	for _, raw := range []string{`["invalid"]`, `[42]`, `{}`, `[null]`} {
		_, err := Merge(db, box, id, Input{AcceptedCategories: json.RawMessage(raw)})
		statusErr(t, err, http.StatusBadRequest)
	}
}
