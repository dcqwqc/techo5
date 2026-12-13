package detect

import "testing"

func TestVideoQuietKeepsAlarmStop(t *testing.T) {
	for _, slot := range []int{0, 1, 2} {
		if !videoWakeBlocked(true, slot) || videoWakeBlocked(false, slot) {
			t.Fatal(slot)
		}
	}
	if videoWakeBlocked(true, StopSlot) {
		t.Fatal("alarm stop blocked")
	}
}
