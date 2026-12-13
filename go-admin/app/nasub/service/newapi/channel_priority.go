package newapi

import (
	"context"
	"net/http"
)

// ChannelPriorityAPI changes a remote channel's priority without touching its
// key, model list, status, or other configuration.
type ChannelPriorityAPI interface {
	SetChannelPriority(ctx context.Context, id int, priority int64) error
}

func (c *Client) SetChannelPriority(ctx context.Context, id int, priority int64) error {
	_, err := c.do(ctx, http.MethodPut, "/api/channel/", struct {
		ID       int   `json:"id"`
		Priority int64 `json:"priority"`
	}{ID: id, Priority: priority})
	return err
}

var _ ChannelPriorityAPI = (*Client)(nil)
