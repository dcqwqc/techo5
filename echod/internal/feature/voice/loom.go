package voice

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"os"
	"strings"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/feature/media"
	"github.com/HuskerMinion/techo5/echod/internal/feature/mute"
	"github.com/HuskerMinion/techo5/echod/internal/hardware/mic"
	"github.com/HuskerMinion/techo5/echod/internal/hardware/speaker"
)

const loomEnabledPath = "/data/techo5-linux/loom-voice.enabled"
const loomAddress = "127.0.0.1:38773"
const loomEnd = "loom-duplex-end"

// Only explicitly enabled, local wake slots select Loom. Other assistants retain their backend.
func loomPhrase(phrase string) bool {
	switch strings.Join(strings.Fields(strings.ToLower(strings.NewReplacer("_", " ", "-", " ").Replace(phrase))), " ") {
	case "hey loom", "hey jarvis":
		return true
	}
	return false
}

func (c *conversation) loomSlot(slot int) bool {
	if c.vs == nil {
		return false
	}
	if _, err := os.Stat(loomEnabledPath); err != nil {
		return false
	}
	phrase, ok := c.phraseFor(slot)
	if !ok || !loomPhrase(phrase) {
		return false
	}
	return true
}

// The native state machine owns the lifetime; continuous PCM is handled by run
// rather than the turn-oriented send queue.
type loomBackend struct{}

func (*loomBackend) Ready() bool        { return true }
func (*loomBackend) Start(string) error { return nil }
func (*loomBackend) Audio([]byte) error { return nil }
func (*loomBackend) End() error         { return nil }
func (*loomBackend) Stop() error        { return nil }
func (*loomBackend) Name() string       { return "loom duplex" }

func loomWrite(w io.Writer, data []byte) error {
	for len(data) > 0 {
		n, err := w.Write(data)
		if err != nil {
			return err
		}
		if n == 0 {
			return io.ErrShortWrite
		}
		data = data[n:]
	}
	return nil
}

func loomHandshake(conn net.Conn) error {
	if err := conn.SetDeadline(time.Now().Add(120 * time.Second)); err != nil {
		return err
	}
	if err := loomWrite(conn, []byte("LOOM1\n")); err != nil {
		return err
	}
	ready := make([]byte, len("LOOM1 OK\n"))
	if _, err := io.ReadFull(conn, ready); err != nil {
		return err
	}
	if string(ready) != "LOOM1 OK\n" {
		return errors.New("Loom rejected session")
	}
	return conn.SetDeadline(time.Time{})
}

func loomMicrophoneAllowed() bool {
	muted, err := mute.Get().Muted()
	return err == nil && !muted
}

func (b *loomBackend) run(ctx context.Context, source *mic.Source, sound *speaker.Driver) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	dialer := net.Dialer{Timeout: 5 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", loomAddress)
	if err != nil {
		return err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	if err := loomHandshake(conn); err != nil {
		return err
	}
	if !loomMicrophoneAllowed() {
		return errors.New("microphone unavailable")
	}

	// No pre-wake audio, no raw ALSA capture and no recording before the handshake.
	frames, unlisten := source.Listen("loom-duplex")
	defer unlisten()
	uplinkDone := make(chan struct{})
	go func() {
		defer close(uplinkDone)
		defer cancel()
		for {
			select {
			case <-ctx.Done():
				return
			case frame, ok := <-frames:
				if !ok || !loomMicrophoneAllowed() {
					return
				}
				data := make([]byte, len(frame)*2)
				for i, sample := range frame {
					binary.LittleEndian.PutUint16(data[i*2:], uint16(sample))
				}
				if conn.SetWriteDeadline(time.Now().Add(3*time.Second)) != nil {
					return
				}
				if loomWrite(conn, data) != nil {
					return
				}
			}
		}
	}()
	// Use native speech arbitration, AEC reference and resampler. A higher-priority
	// alarm/call may preempt the claim and closes the conversation.
	claim := sound.ClaimSpeech("loom-duplex", func(playCtx context.Context, p *speaker.Player) error {
		stopPlay := context.AfterFunc(playCtx, cancel)
		defer stopPlay()
		var louder media.Louder
		raw := make([]byte, 640) // 20 ms, 16 kHz, S16LE
		pcm := make([]int16, len(raw)/2)
		for ctx.Err() == nil && playCtx.Err() == nil {
			if err := conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
				return err
			}
			if _, err := io.ReadFull(conn, raw); err != nil {
				return err
			}
			for i := range pcm {
				pcm[i] = int16(binary.LittleEndian.Uint16(raw[i*2:]))
			}
			// Bound queued delay rather than replaying a stale response after a stall.
			if p.Queued() > 9600 {
				p.Drain()
			}
			p.PlayVoice(media.ForSpeaker(pcm, &louder))
		}
		return nil
	})
	select {
	case <-ctx.Done():
	case <-claim.Done():
	}
	cancel()
	<-uplinkDone
	return claim.Err()
}
