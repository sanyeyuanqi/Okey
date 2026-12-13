package channels

import "encoding/json"

// The adapter reads the key format from the per-channel settings object.
// Keep other upstream settings exactly as configured.
func applyAWSKeyKind(settings, kind string) (string, error) {
	fields := map[string]json.RawMessage{}
	if settings != "" {
		if err := json.Unmarshal([]byte(settings), &fields); err != nil {
			return "", err
		}
		if fields == nil {
			fields = make(map[string]json.RawMessage)
		}
	}
	value, err := json.Marshal(kind)
	if err != nil {
		return "", err
	}
	fields["aws_key_type"] = value
	raw, err := json.Marshal(fields)
	return string(raw), err
}
