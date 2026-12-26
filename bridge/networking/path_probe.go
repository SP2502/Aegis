package networking

import (
	"encoding/hex"
	"strings"
)

func validPathProbe(name, value string) bool {
	const suffix = ".aegis.invalid."
	if !strings.HasSuffix(name, suffix) || len(name) != 32+len(suffix) || len(value) != 32 {
		return false
	}
	_, a := hex.DecodeString(strings.TrimSuffix(name, suffix))
	_, b := hex.DecodeString(value)
	return a == nil && b == nil
}
