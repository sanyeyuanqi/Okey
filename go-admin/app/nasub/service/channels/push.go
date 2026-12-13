package channels

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"time"
)

// nameAlphabet is the random suffix's alphabet: unambiguous letters and digits.
const nameAlphabet = "abcdefghjkmnpqrstuvwxyz23456789"

// PushName generates a local batch label from its seed, timestamp and nonce.
func PushName(label string) string {
	now := time.Now()
	suffix := make([]byte, 4)
	for i := range suffix {
		n, _ := rand.Int(rand.Reader, big.NewInt(int64(len(nameAlphabet))))
		suffix[i] = nameAlphabet[n.Int64()]
	}
	return fmt.Sprintf("%s-%s-%s", label, now.Format("20060102-150405"), string(suffix))
}
