package apis

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-admin-team/go-admin-core/v2/logger"
	"github.com/go-admin-team/go-admin-core/v2/sdk/pkg"
)

func TestDirectChannelModeIsOptional(t *testing.T) {
	for _, raw := range []string{`{"model":"example"}`, `{"mode":"channel","model":"example"}`} {
		var req channelDirectTestRequest
		if err := binding.JSON.BindBody([]byte(raw), &req); err != nil || req.Model != "example" {
			t.Fatalf("request %s: %v", raw, err)
		}
	}
}

func TestDirectChannelRejectsMalformedRequest(t *testing.T) {
	for _, tc := range []struct{ id, body string }{
		{"abc", "{}"}, {"0", "{}"}, {"1", "{"}, {"1", `{"mode":"all-keys"}`},
	} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
		c.Params = gin.Params{{Key: "id", Value: tc.id}}
		c.Set(pkg.LoggerKey, logger.NewHelper(logger.DefaultLogger))
		Channels{}.TestChannelDirect(c)
		var response struct{ Code int }
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil || response.Code != 400 {
			t.Fatalf("expected 400: %s", w.Body.String())
		}
	}
}
