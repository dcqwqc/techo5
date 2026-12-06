package detect

import (
	"github.com/HuskerMinion/techo5/echod/internal/lib/wake"
	"testing"
)

func TestLoomStopThreshold(t *testing.T) {
	for _, v := range []float64{0.5, 0.55, 0.6, 0.8, 1, 1.01} {
		want := v
		if v < 1 && v > 0.55 {
			want = 0.55
		}
		if got := loomStopThreshold(v); got != want {
			t.Fatalf("%v: %v != %v", v, got, want)
		}
	}
}
func TestLoomOnceModelIdentity(t *testing.T) {
	m := wake.Model{ID: "loom_once", Phrase: "Loom", Kind: wake.KindMicroWakeWord}
	if _, ok := loomOnceModel([]wake.Model{m}); !ok {
		t.Fatal("valid model not recognized")
	}
	m.Phrase = "Hey Loom"
	if _, ok := loomOnceModel([]wake.Model{m}); ok {
		t.Fatal("wrong model accepted")
	}
}
