package dto

type CategoryModelMappingEntry struct {
	Model         string `json:"model"`
	UpstreamModel string `json:"upstreamModel"`
}

type CategoryModelMappingsView struct {
	CategoryCode string                      `json:"categoryCode"`
	Mappings     []CategoryModelMappingEntry `json:"mappings"`
}

type CategoryModelMappingsSaveReq struct {
	Mappings []CategoryModelMappingEntry `json:"mappings"`
}
