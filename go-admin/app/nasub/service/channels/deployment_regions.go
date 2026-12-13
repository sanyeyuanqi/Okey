package channels

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	"go-admin/app/nasub/models"
)

// Vertex's "other" field accepts free-form input. Display only the geographic
// region form used by Vertex or its global endpoint, never object keys.
var publicVertexRegion = regexp.MustCompile(`^(global|(africa|asia|australia|europe|me|northamerica|southamerica|us)-(central|north|south|(north|south)?(east|west))[1-9][0-9]?)$`)

func deploymentRegions(sp Spec) []string {
	switch sp.Type {
	case typeAWS:
		if len(sp.AWSRegion) <= 63 && bedrockRegion.MatchString(sp.AWSRegion) {
			return []string{sp.AWSRegion}
		}
	case typeVertex, models.ChannelTypeVertexClaude:
		raw := strings.TrimSpace(sp.Other)
		if publicVertexRegion.MatchString(raw) {
			return []string{raw}
		}
		var routes map[string]string
		if json.Unmarshal([]byte(raw), &routes) != nil {
			return nil
		}
		regions := make([]string, 0, len(routes))
		for model, region := range routes {
			if strings.TrimSpace(model) == "" || !publicVertexRegion.MatchString(region) {
				return nil
			}
			regions = append(regions, region)
		}
		slices.Sort(regions)
		return slices.Compact(regions)
	}
	return nil
}
