package models

import "slices"

// RetiredChannelWorkflowAPIs are route patterns removed with the local channel
// groups and billing pages. Role saves can receive stale API associations while
// an installation is being upgraded. Use the same exact patterns as the cleanup.
func RetiredChannelWorkflowAPIs() []string {
	const api = "/api/v1/nasub/"
	return []string{
		api + "channel-groups", api + "channel-groups/:id", api + "channel-groups/:id/status",
		api + "rate-applies", api + "rate-applies/:id/review",
		api + "portal/rate-applies", api + "portal/rate-applies/groups",
		api + "request-logs", api + "portal/request-logs", api + "settlements/all",
		api + "users/:id/rates", api + "users/:id/rates/:groupId",
	}
}

// RetiredInstanceAPIs lists the removed manual connection test, template
// management endpoints and the template editor's two private lookup routes.
func RetiredInstanceAPIs() []string {
	const api = "/api/v1/nasub/"
	return []string{
		api + "pools/test", api + "pools/:id/groups", api + "pool-dialects",
		api + "templates", api + "templates/:id", api + "templates/:id/status",
	}
}

func IsRetiredAPI(path, method string) bool {
	if path == "/api/v1/nasub/channel-anomalies" && method == "GET" {
		return true
	}
	return slices.Contains(RetiredChannelWorkflowAPIs(), path) || slices.Contains(RetiredInstanceAPIs(), path)
}
