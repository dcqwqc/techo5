package mic

import "testing"

func TestStereoDirection(t *testing.T) {
	left := make([]int16, 320)
	right := make([]int16, 320)
	var x uint32 = 12345
	for i := range left {
		x = x*1664525 + 1013904223
		left[i] = int16(x>>20) - 2048
		if i >= 3 {
			right[i] = left[i-3]
		}
	}
	if pos, ok := stereoDirection(left, right); !ok || pos >= -0.4 {
		t.Fatalf("left: %v %v", pos, ok)
	}
	if pos, ok := stereoDirection(right, left); !ok || pos <= 0.4 {
		t.Fatalf("right: %v %v", pos, ok)
	}
	if _, ok := stereoDirection(left, left); ok {
		t.Fatal("duplicate mono must not imply direction")
	}
	if _, ok := stereoDirection(make([]int16, 320), make([]int16, 320)); ok {
		t.Fatal("silence is not directional")
	}
}
