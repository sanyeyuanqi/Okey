package channels

import (
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"unicode"

	"go-admin/app/nasub/service/newapi"
)

// New API errors may quote an opaque provider credential or a proxy password
// that has no recognizable prefix. Mask actual submitted values as well as
// upstream token patterns before a receipt is retained.
func uploadJobRedactor(req CreateRequest) func(string) string {
	var sensitive []string
	add := func(s string) {
		if s != "" {
			sensitive = append(sensitive, s)
		}
	}
	add(req.Key)
	for _, line := range strings.Split(req.Key, "\n") {
		add(line)
		for _, part := range strings.FieldsFunc(line, func(r rune) bool { return r == '|' || r == ',' || unicode.IsSpace(r) }) {
			add(part)
		}
	}
	// A service account may be pasted as pretty JSON or as one JSON per line.
	addPrivateKey := func(raw string) {
		var v struct {
			PrivateKey string `json:"private_key"`
		}
		if json.Unmarshal([]byte(raw), &v) == nil && v.PrivateKey != "" {
			add(v.PrivateKey)
			for _, line := range strings.Split(v.PrivateKey, "\n") {
				add(line)
			}
		}
	}
	if strings.Contains(req.Key, "private_key") {
		addPrivateKey(req.Key)
		for _, line := range strings.Split(req.Key, "\n") {
			addPrivateKey(line)
		}
	}
	for _, proxy := range splitProxyLines(req.Proxy) {
		add(proxy)
		u, err := url.Parse(proxy)
		if err == nil && u.User != nil {
			p, _ := u.User.Password()
			add(p)
			add(u.User.String())
		}
	}
	slices.SortFunc(sensitive, func(a, b string) int {
		if len(a) != len(b) {
			return len(b) - len(a)
		}
		return strings.Compare(a, b)
	})
	pairs := make([]string, 0, len(sensitive)*2)
	for _, s := range slices.Compact(sensitive) {
		pairs = append(pairs, s, "••••")
	}
	replace := strings.NewReplacer(pairs...)
	return func(s string) string { return newapi.MaskKeys(replace.Replace(s)) }
}
