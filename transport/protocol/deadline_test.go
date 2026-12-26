package protocol

import (
	"testing"
	"time"
)

func TestSafeSearchDeadlineIsBoundedAndDistinct(t *testing.T) {
	if ClientTimeout("safesearch.verify") != 20*time.Second || ClientTimeout("safesearch.getStatus") != 10*time.Second || NetworkOperation("safesearch.verify") {
		t.Fatal("verification timeout classification")
	}
}
