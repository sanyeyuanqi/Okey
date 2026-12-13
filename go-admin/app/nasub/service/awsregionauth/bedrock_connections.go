package awsregionauth

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"io"
	"os"
	"strconv"
	"strings"
)

const bedrockConnectionsEnv = "NASUB_BEDROCK_CONNECTIONS_FILE"
const maxBedrockConnectionsBytes = 1 << 20

type bedrockConnection struct {
	credential string
	digest     [sha256.Size]byte
}

// ResolveBedrockConnections returns the operator-provided credentials for this
// local owner, in submission order. A miss anywhere rejects the whole batch.
func ResolveBedrockConnections(ownerID int64, submitted []string) ([]string, error) {
	path := os.Getenv(bedrockConnectionsEnv)
	if path == "" || ownerID <= 0 || len(submitted) == 0 {
		return nil, ErrUnverified
	}
	inventory, err := readBedrockConnections(path, ownerID)
	if err != nil {
		return nil, err
	}
	if len(inventory) == 0 {
		return nil, ErrUnverified
	}
	matched := make([]string, len(submitted))
	allFound := 1
	for i, key := range submitted {
		digest := sha256.Sum256([]byte(key))
		found, index := 0, 0
		for j := range inventory {
			equal := subtle.ConstantTimeCompare(digest[:], inventory[j].digest[:])
			index = subtle.ConstantTimeSelect(equal, j, index)
			found |= equal
		}
		matched[i] = inventory[index].credential
		allFound &= found
	}
	if allFound == 0 {
		return nil, ErrUnverified
	}
	return matched, nil
}

func readBedrockConnections(path string, ownerID int64) ([]bedrockConnection, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, ErrUnavailable
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxBedrockConnectionsBytes {
		return nil, ErrUnavailable
	}
	raw, err := io.ReadAll(io.LimitReader(file, maxBedrockConnectionsBytes+1))
	if err != nil || len(raw) > maxBedrockConnectionsBytes {
		return nil, ErrUnavailable
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	if start, err := dec.Token(); err != nil || start != json.Delim('{') {
		return nil, ErrUnavailable
	}
	// Read object keys individually so a repeated supplier ID cannot silently
	// overwrite an earlier entry. A credential must have one unambiguous owner.
	owners := make(map[int64]bool)
	registered := make(map[[sha256.Size]byte]bool)
	var inventory []bedrockConnection
	for dec.More() {
		field, err := dec.Token()
		label, ok := field.(string)
		id, parseErr := strconv.ParseInt(label, 10, 64)
		if err != nil || !ok || parseErr != nil || id <= 0 || strconv.FormatInt(id, 10) != label || owners[id] {
			return nil, ErrUnavailable
		}
		owners[id] = true
		var credentials []string
		if err := dec.Decode(&credentials); err != nil || credentials == nil {
			return nil, ErrUnavailable
		}
		for _, key := range credentials {
			digest := sha256.Sum256([]byte(key))
			if !validBedrockConnection(key) || registered[digest] {
				return nil, ErrUnavailable
			}
			registered[digest] = true
			if id == ownerID {
				inventory = append(inventory, bedrockConnection{key, digest})
			}
		}
	}
	if end, err := dec.Token(); err != nil || end != json.Delim('}') {
		return nil, ErrUnavailable
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, ErrUnavailable
	}
	return inventory, nil
}

func validBedrockConnection(key string) bool {
	if strings.IndexFunc(key, func(r rune) bool { return r < '!' || r > '~' || r == '*' || r == '?' }) >= 0 {
		return false
	}
	id, secret, pair := strings.Cut(key, "|")
	if strings.HasPrefix(id, "ABSK") {
		return !pair && len(id) > len("ABSK")
	}
	return pair && id != "" && secret != "" && !strings.Contains(secret, "|")
}
