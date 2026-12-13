package models

import (
	"strconv"
	"strings"
)

const OpenRouterChannelType = 20

// OpenRouterModelAliases maps the original catalogue entries to distinct public
// IDs. Keep the original names in storage so existing templates remain identifiable
// even after an operator edits or clears the upstream redirects.
func OpenRouterModelAliases(catalogue string) map[string]string {
	aliases := make(map[string]string)
	used := make(map[string]bool)
	names := strings.Split(catalogue, ",")
	for _, value := range names {
		name := strings.TrimSpace(value)
		at := strings.LastIndexByte(name, '/')
		if name != "" && (at < 1 || at == len(name)-1) {
			aliases[name], used[name] = name, true
		}
	}
	for _, value := range names {
		name := strings.TrimSpace(value)
		if name == "" || aliases[name] != "" {
			continue
		}
		at := strings.LastIndexByte(name, '/')
		id := name[at+1:]
		if used[id] {
			base := id + "@" + strings.ReplaceAll(name[:at], "/", "~")
			id = base
			for n := 2; used[id]; n++ {
				suffix := "-" + strconv.Itoa(n)
				chars := []rune(base)
				id = string(chars[:min(len(chars), 128-len(suffix))]) + suffix
			}
		}
		aliases[name], used[id] = id, true
	}
	return aliases
}
