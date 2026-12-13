package audit

import (
	"bytes"
	"encoding/json"
	"net/url"
	"strings"

	"go-admin/app/nasub/service/newapi"
)

const masked = "****"

var fieldSeparators = strings.NewReplacer("-", "", "_", "", ".", "", " ", "")

func sensitiveField(name string) bool {
	name = fieldSeparators.Replace(strings.ToLower(name))
	for _, suffix := range []string{"password", "passwd", "pwd", "token", "secret", "key", "keys", "authorization", "cookie", "credentials"} {
		if strings.HasSuffix(name, suffix) {
			return true
		}
	}
	return name == "pat" || name == "dsn" || name == "totp" || name == "otp"
}

func redactQuery(raw string) string {
	values, err := url.ParseQuery(raw)
	if err != nil {
		return masked // 包括在百分号编码中间截断的旧查询串
	}
	for name, list := range values {
		if sensitiveField(name) {
			values.Set(name, masked)
			continue
		}
		for i, v := range list {
			list[i] = newapi.MaskKeys(v)
		}
	}
	return values.Encode()
}

// 只处理已经选入审计的字段，不采集请求体。查询旧记录时也打码，不改历史数据。
func redactDetail(raw json.RawMessage) json.RawMessage {
	fields := redactedFields(raw)
	if fields == nil {
		return nil
	}
	out, _ := json.Marshal(fields)
	return out
}

func redactedFields(raw json.RawMessage) map[string]any {
	if len(raw) == 0 {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var fields map[string]any
	if err := dec.Decode(&fields); err != nil {
		return nil
	}
	redactValue(fields)
	return fields
}

func redactValue(value any) any {
	switch v := value.(type) {
	case map[string]any:
		for name, field := range v {
			switch {
			case sensitiveField(name):
				v[name] = masked
			case name == "query":
				if query, ok := field.(string); ok {
					v[name] = redactQuery(query)
				} else {
					v[name] = redactValue(field)
				}
			default:
				v[name] = redactValue(field)
			}
		}
	case []any:
		for i, item := range v {
			v[i] = redactValue(item)
		}
	case string:
		return newapi.MaskKeys(v)
	}
	return value
}
