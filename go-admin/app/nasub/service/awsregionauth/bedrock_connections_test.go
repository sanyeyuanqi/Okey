package awsregionauth

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestResolveBedrockConnections(t *testing.T) {
	const pair = "AKIATESTONLY|synthetic-owner-one"
	const bearer = "ABSKsynthetic-owner-one"
	const other = "AKIATESTONLY|synthetic-owner-two"
	file := filepath.Join(t.TempDir(), "connections.json")
	t.Setenv(bedrockConnectionsEnv, file)
	write := func(contents string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(`{"11":["` + pair + `","` + bearer + `"],"22":["` + other + `"]}`)
	request := []string{bearer, pair, bearer}
	got, err := ResolveBedrockConnections(11, request)
	if err != nil || !slices.Equal(got, request) {
		t.Fatal("registered connections must resolve in submission order")
	}
	for _, tc := range []struct {
		name  string
		owner int64
		keys  []string
	}{
		{"other supplier", 22, []string{bearer}},
		{"unknown supplier", 33, []string{pair}},
		{"invalid owner", 0, []string{pair}},
		{"mixed owners", 11, []string{pair, other}},
		{"empty batch", 11, nil},
		{"access ID only", 11, []string{"AKIATESTONLY"}},
		{"bearer prefix only", 11, []string{"ABSKsynthetic"}},
		{"incorrect secret", 11, []string{"AKIATESTONLY|incorrect"}},
		{"changed case", 11, []string{strings.ToLower(bearer)}},
		{"surrounding spaces", 11, []string{pair + " "}},
		{"region suffix", 11, []string{pair + "|us-east-1"}},
		{"uploaded file path", 11, []string{file}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got, err := ResolveBedrockConnections(tc.owner, tc.keys); got != nil || !errors.Is(err, ErrUnverified) {
				t.Fatal("expected no credentials and a generic authorization miss")
			}
		})
	}
	write(`{"11":[]}`)
	if got, err := ResolveBedrockConnections(11, request); got != nil || !errors.Is(err, ErrUnverified) {
		t.Fatal("revocation must apply on the next lookup")
	}
	t.Setenv(bedrockConnectionsEnv, "")
	if got, err := ResolveBedrockConnections(11, request); got != nil || !errors.Is(err, ErrUnverified) {
		t.Fatal("an optional inventory must not be required")
	}
}

func TestResolveBedrockConnectionsInvalidInventory(t *testing.T) {
	const credential = "ABSKsynthetic-confidential-value"
	const valid = `{"11":["` + credential + `"]}`
	file := filepath.Join(t.TempDir(), "private-path.json")
	t.Setenv(bedrockConnectionsEnv, file)
	check := func(t *testing.T) {
		t.Helper()
		got, err := ResolveBedrockConnections(11, []string{credential})
		if got != nil || err != ErrUnavailable {
			t.Fatal("invalid inventory must return only the generic configuration error")
		}
		if strings.Contains(err.Error(), credential) || strings.Contains(err.Error(), file) {
			t.Fatal("configuration error revealed a credential or its location")
		}
	}
	t.Run("missing configured file", check)
	for _, tc := range []struct{ name, contents string }{
		{"invalid JSON", valid[:len(valid)-1]},
		{"trailing document", valid + "{}"},
		{"wrong root type", "[]"},
		{"null list", `{"11":null}`},
		{"invalid supplier ID", `{"0":[]}`},
		{"ambiguous supplier ID", `{"011":[]}`},
		{"duplicate supplier entry", `{"11":[],"11":[]}`},
		{"shared credential", `{"11":["` + credential + `"],"22":["` + credential + `"]}`},
		{"incomplete pair", `{"11":["AKIATESTONLY|"]}`},
		{"incomplete bearer", `{"11":["ABSK"]}`},
		{"region stored in inventory", `{"11":["AKIATESTONLY|synthetic|us-east-1"]}`},
		{"wildcard", `{"11":["AKIATESTONLY|*"]}`},
		{"oversized", valid + strings.Repeat(" ", maxBedrockConnectionsBytes)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(file, []byte(tc.contents), 0600); err != nil {
				t.Fatal(err)
			}
			check(t)
		})
	}
}
