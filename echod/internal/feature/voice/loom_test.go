package voice

import (
	"io"
	"net"
	"testing"
)

func TestLoomPhrase(t *testing.T) {
	for _, phrase := range []string{"Hey Loom", "HEY JARVIS", " hey  loom ", "hey_jarvis"} {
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
