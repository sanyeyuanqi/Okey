package connection

import (
	"encoding/json"
	"net/http"

	"go-admin/app/nasub/models"
)

// Missing preserves the stored rule; explicit null restores template inheritance.
// Parsing an int rejects decimals, strings and booleans instead of coercing them.
func mergePushRank(raw json.RawMessage, old *int, label string) (*int, error) {
	if raw == nil {
		return old, nil
	}
	var value *int
	if err := json.Unmarshal(raw, &value); err != nil || value != nil && (*value < 1 || int64(*value) > 2147483647) {
		return nil, errf(http.StatusBadRequest, "%s须为 1–2147483647 的整数，留空则沿用模板默认值", label)
	}
	return value, nil
}

func samePushRank(a, b *int) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}

func mergePushRanks(m *Merged, row models.Pool, in Input) error {
	var err error
	m.PushPriority, err = mergePushRank(in.PushPriority, row.PushPriority, "推送优先级")
	if err != nil {
		return err
	}
	m.PushWeight, err = mergePushRank(in.PushWeight, row.PushWeight, "推送权重")
	if err != nil {
		return err
	}
	if !samePushRank(m.PushPriority, row.PushPriority) {
		m.Fields = append(m.Fields, "push_priority")
	}
	if !samePushRank(m.PushWeight, row.PushWeight) {
		m.Fields = append(m.Fields, "push_weight")
	}
	return nil
}
