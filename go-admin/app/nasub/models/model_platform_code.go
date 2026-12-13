package models

import (
	"strconv"
	"strings"
)

// Platform codes identify operator-defined groups, independently of the model
// category codes within them. Keep generation stable for legacy client writes.
func NormalizeModelPlatformCode(code string) string {
	return strings.ToLower(strings.TrimSpace(code))
}

func IsValidModelPlatformCode(code string) bool {
	if len(code) < 1 || len(code) > 64 {
		return false
	}
	for i := range len(code) {
		c := code[i]
		if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' {
			continue
		}
		if i > 0 && (c == '_' || c == '-') {
			continue
		}
		return false
	}
	return true
}

func ModelPlatformCodeBase(name string, id int) string {
	var out strings.Builder
	separator := false
	for _, c := range strings.ToLower(strings.TrimSpace(name)) {
		if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '-' {
			out.WriteByte(byte(c))
			separator = false
		} else if !separator {
			out.WriteByte('_')
			separator = true
		}
	}
	base := strings.Trim(out.String(), "_-")
	if len(base) > 64 {
		base = strings.TrimRight(base[:64], "_-")
	}
	if base == "" {
		base = "platform_" + strconv.Itoa(id)
	}
	return base
}

func ModelPlatformCodeCandidate(base string, ordinal int) string {
	if ordinal <= 1 {
		return base
	}
	suffix := "_" + strconv.Itoa(ordinal)
	limit := 64 - len(suffix)
	if len(base) > limit {
		base = strings.TrimRight(base[:limit], "_-")
	}
	return base + suffix
}
