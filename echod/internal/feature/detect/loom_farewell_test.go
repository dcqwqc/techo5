package detect

import (
	"github.com/HuskerMinion/techo5/echod/internal/feature/phone"
	"github.com/HuskerMinion/techo5/echod/internal/lib/wake"
	"testing"
)

func TestLoomFarewellScope(t *testing.T) {
	active := heard{phase: phone.Idle, turnOpen: true}
	for _, cue := range []int32{1, 2, 3} {
		if !loomFarewellAllowed(cue, active) {
			t.Fatalf("cue %d rejected", cue)
		}
	}
	for _, cue := range []int32{0} {
		if loomFarewellAllowed(cue, active) {
			t.Fatalf("unsafe cue %d accepted", cue)
		}
	}
	for _, h := range []heard{
		{phase: phone.Talking, turnOpen: true},
		{phase: phone.Idle, turnOpen: true, ringing: true},
		{phase: phone.Idle, turnOpen: true, talkBack: true},
		{phase: phone.Idle, turnOpen: true, takes: true},
		{phase: phone.Idle, turnOpen: true, waiting: true},
		{phase: phone.Idle},
	} {
		if loomFarewellAllowed(2, h) {
			t.Fatalf("unsafe state %+v accepted", h)
		}
	}
}

func TestLoomFarewellModel(t *testing.T) {
	model := wake.Model{ID: "bye_loom", Phrase: "Bye Loom", Kind: wake.KindMicroWakeWord}
	if _, ok := loomFarewellModel([]wake.Model{model}, nil); !ok {
		t.Fatal("valid model rejected")
	}
	if _, ok := loomFarewellModel([]wake.Model{model}, []string{"bye_loom"}); ok {
		t.Fatal("wake conflict accepted")
	}
	if _, ok := loomFarewellModel(nil, nil); ok {
		t.Fatal("missing model accepted")
	}
	model.Phrase = "Stop"
	if _, ok := loomFarewellModel([]wake.Model{model}, nil); ok {
		t.Fatal("wrong phrase accepted")
	}
}
