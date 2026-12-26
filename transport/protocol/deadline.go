package protocol

import "time"

// Network maintenance is bounded but slower than ordinary local policy reads.
func NetworkOperation(op string) bool {
	switch op {
	case "network.getAdapters", "network.checkCompatibility", "network.prepareActivation", "network.activate", "network.deactivate", "network.verify", "network.recover":
		return true
	}
	return false
}
func ClientTimeout(op string) time.Duration {
	if op == "intelligence.getDatasetInfo" {
		return 75 * time.Second
	}
	if op == "safesearch.verify" {
		return 20 * time.Second
	}
	if NetworkOperation(op) {
		// Allow the server to finish independent rollback after activation times out.
		return 175 * time.Second
	}
	return 10 * time.Second
}
