package ids

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

func NewRuleID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("rand: %w", err)
	}
	return hex.EncodeToString(b), nil
}

func AlertID(ruleID, symbol, triggeredAt string) string {
	sum := sha256.Sum256([]byte(ruleID + "|" + symbol + "|" + triggeredAt))
	return hex.EncodeToString(sum[:])[:32]
}
