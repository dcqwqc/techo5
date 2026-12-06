package voice

import (
	"io"
	"net"
	"testing"
)

func TestLoomPhrase(t *testing.T) {
	for _, phrase := range []string{"Hey Loom", "HEY JARVIS", " hey  loom ", "hey_jarvis", "Loom"} {
		if !loomPhrase(phrase) {
			t.Fatalf("rejected %q", phrase)
		}
	}
	if loomPhrase("Alexa") {
		t.Fatal("unrelated wake word selected")
	}
}

func TestLoomHandshake(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	go func() {
		hello := make([]byte, 6)
		if _, err := io.ReadFull(b, hello); err != nil || string(hello) != "LOOM1\n" {
			return
		}
		_, _ = b.Write([]byte("LOOM1 OK\n"))
	}()
	if err := loomHandshake(a); err != nil {
		t.Fatal(err)
	}
}

func TestLoomAudioCue(t *testing.T) {
	if loomAudible(make([]int16, 320)) {
		t.Fatal("silence is not a reply")
	}
	if !loomAudible([]int16{1000, -1000, 1000, -1000}) {
		t.Fatal("speech energy missed")
	}
	loomCue.Store(1)
	defer loomCue.Store(0)
	if LoomCue() != 1 {
		t.Fatal("connecting cue missing")
	}
	loomCue.Store(2)
	loomReplyAt.Store(0)
	if LoomCue() != 2 {
		t.Fatal("ready cue missing")
	}
}

func TestLoomStartupQueueBounded(t *testing.T) {
	q := make(chan []int16, 3)
	for i := int16(1); i <= 5; i++ {
		loomEnqueue(q, []int16{i})
	}
	if len(q) != 3 {
		t.Fatal("wrong queue length")
	}
	for i := int16(3); i <= 5; i++ {
		if v := <-q; v[0] != i {
			t.Fatalf("got %d want %d", v[0], i)
		}
	}
}

func TestLoomSingleHandshake(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	go func() {
		hello := make([]byte, 6)
		if _, err := io.ReadFull(b, hello); err != nil || string(hello) != "LOOM3\n" {
			b.Close()
			return
		}
		_, _ = b.Write([]byte("LOOM1 OK\n"))
	}()
	if err := loomHandshakeMode(a, true); err != nil {
		t.Fatal(err)
	}
}
