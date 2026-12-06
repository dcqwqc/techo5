package voice

import (
	"testing"
	"time"
)

// Cancel request ends a request that is running, and does nothing with none running.
func TestCancelRequestEndsARunningRequest(t *testing.T) {
	c := thinkingTurn(t)
	v := &Voice{turn: c}

	v.CancelRequest()
	select {
	case e := <-c.events:
		if e.kind != evCancel {
			t.Fatalf("the press posted %v, want a cancel", e.kind)
		}
		c.handle(e)
	case <-time.After(time.Second):
		t.Fatal("the press during a request did nothing")
	}
	if c.Busy() {
		t.Fatalf("the request is still %s", c.phase)
	}

	v.CancelRequest()
	select {
	case e := <-c.events:
		t.Errorf("a press with no request running posted %v", e.kind)
	default:
	}
}

func TestLoomStopWhileListening(t *testing.T) {
	c := thinkingTurn(t)
	v := &Voice{turn: c}
	loomCue.Store(2)
	defer loomCue.Store(0)
	v.Interrupt()
	select {
	case e := <-c.events:
		if e.kind != evCancel {
			t.Fatalf("expected cancel, got %v", e.kind)
		}
		c.handle(e)
	case <-time.After(time.Second):
		t.Fatal("Stop must cancel silent Loom")
	}
	if c.Busy() {
		t.Fatal("Loom still busy")
	}
}

func TestLoomFarewellWhileSpeaking(t *testing.T) {
	c := thinkingTurn(t)
	v := &Voice{turn: c}
	loomCue.Store(2)
	loomReplyAt.Store(time.Now().UnixNano())
	defer loomCue.Store(0)
	defer loomReplyAt.Store(0)
	if LoomCue() != 3 || !v.CancelLoom() {
		t.Fatal("farewell must cancel playback")
	}
	select {
	case e := <-c.events:
		if e.kind != evCancel {
			t.Fatalf("expected cancel, got %v", e.kind)
		}
		c.handle(e)
	case <-time.After(time.Second):
		t.Fatal("no cancellation")
	}
	if c.Busy() {
		t.Fatal("Loom still busy")
	}
}
