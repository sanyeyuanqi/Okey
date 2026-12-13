package models

// BillingKeyVersion is a site's credential order from a given UTC epoch second.
// A nil Slots slice marks an interval when the active credentials are unknown.
type BillingKeyVersion struct {
	From         int64    `json:"from"`
	Slots        []string `json:"slots,omitempty"`
	Pending      string   `json:"pending,omitempty"`
	Deadline     int64    `json:"deadline,omitempty"`
	OverlapUntil int64    `json:"overlapUntil,omitempty"`
}

const UnresolvedBillingKey = "unresolved"

func BillingKeyAt(history []BillingKeyVersion, at int64, slot *int) string {
	for i := len(history) - 1; i >= 0; i-- {
		version := history[i]
		if at < version.From {
			continue
		}
		if slot == nil && len(version.Slots) == 1 {
			return version.Slots[0]
		}
		if slot != nil && *slot >= 0 && *slot < len(version.Slots) {
			return version.Slots[*slot]
		}
		return UnresolvedBillingKey
	}
	// No version yet: preserve the legacy supply/slot identity in billing.
	return ""
}
