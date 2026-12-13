package voice

import (
	"testing"
	"time"
)

func TestVideoQuietLeaseExpiry(t *testing.T) {
	if !videoQuietAge(time.Second) || videoQuietAge(15*time.Second) || videoQuietAge(-time.Second) {
		t.Fatal("invalid expiry")
	}
}
