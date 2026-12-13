package newapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
)

// UpstreamGroups reads the instance administrator's group catalogue. New API
// enumerates a map, so sort the names before presenting them as choices.
func UpstreamGroups(ctx context.Context, api PoolAPI) ([]string, error) {
	raw, err := api.Data(ctx, http.MethodGet, "/api/group/", nil)
	if err != nil {
		return nil, err
	}
	var names []string
	if err := json.Unmarshal(raw, &names); err != nil || names == nil {
		return nil, errors.New("new-api GET /api/group/: expected a list of group names")
	}
	for i, name := range names {
		names[i] = strings.TrimSpace(name)
	}
	names = slices.DeleteFunc(names, func(name string) bool { return name == "" })
	slices.Sort(names)
	return slices.Compact(names), nil
}
