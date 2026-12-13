package voice

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"log/slog"
	"math"
	"net"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/feature/media"
	"github.com/HuskerMinion/techo5/echod/internal/feature/mute"
	"github.com/HuskerMinion/techo5/echod/internal/hardware/mic"
	"github.com/HuskerMinion/techo5/echod/internal/hardware/speaker"
)

const loomEnabledPath = "/data/techo5-linux/loom-voice.enabled"
const loomAddress = "127.0.0.1:38773"
const loomEnd = "loom-duplex-end"
const LoomOnceSlot = 2

// LoomCue is the actual duplex transport state, not the turn-oriented HA phase.
// 0 idle, 1 connecting, 2 ready, 3 playing a reply.
var loomCue atomic.Int32
var loomReplyAt atomic.Int64
var loomDirectionAt atomic.Int64
var loomDirectionBits atomic.Uint64

func LoomEnabled() bool {
	_, err := os.Stat(loomEnabledPath)
	return err == nil
}

// LoomVideoQuiet is a short-lived playback lease, not a microphone cut.
// It expires on its own if the projector bridge or network fails.
func LoomVideoQuiet() bool {
	if !LoomEnabled() {
		return false
	}
	info, err := os.Stat("/run/loom-video-quiet")
	return err == nil && videoQuietAge(time.Since(info.ModTime()))
}

func videoQuietAge(age time.Duration) bool {
	return age >= 0 && age < 15*time.Second
}

func LoomCue() int32 {
	phase := loomCue.Load()
	if phase == 2 && time.Now().UnixNano()-loomReplyAt.Load() < int64(400*time.Millisecond) {
		return 3
	}
	return phase
}

// LoomDirection is a local, speech-gated visual estimate. Unknown or stale
// directions deliberately fade back to a neutral strip.
func LoomDirection() (float64, float64) {
	at := loomDirectionAt.Load()
	age := float64(time.Now().UnixNano()-at) / float64(time.Second)
	if at == 0 || age < 0 || age >= 0.65 {
		return 0.5, 0
	}
	return math.Float64frombits(loomDirectionBits.Load()), min(1.0, (0.65-age)/0.35)
}

func loomAudible(pcm []int16) bool {
	var energy int64
	for _, sample := range pcm {
		x := int64(sample)
		energy += x * x
	}
	return len(pcm) > 0 && energy/int64(len(pcm)) > 140*140
}

// Only explicitly enabled, local wake slots select Loom. Other assistants retain their backend.
func loomPhrase(phrase string) bool {
	switch strings.Join(strings.Fields(strings.ToLower(strings.NewReplacer("_", " ", "-", " ").Replace(phrase))), " ") {
	case "hey loom", "hey jarvis", "loom":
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
type loomBackend struct{ once bool }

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

func loomHandshake(conn net.Conn) error { return loomHandshakeMode(conn, false) }

func loomHandshakeMode(conn net.Conn, once bool) error {
	if err := conn.SetDeadline(time.Now().Add(120 * time.Second)); err != nil {
		return err
	}
	hello := "LOOM1\n"
	if once {
		hello = "LOOM3\n"
	}
	if err := loomWrite(conn, []byte(hello)); err != nil {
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

// Only post-wake frames enter this bounded in-memory queue. On a slow
// connection, discard the oldest frame rather than blocking the mic source.
const loomStartupFrames = 250 // five seconds at 20 ms

func loomEnqueue(queue chan []int16, frame []int16) {
	select {
	case queue <- frame:
		return
	default:
	}
	select {
	case <-queue:
	default:
	}
	select {
	case queue <- frame:
	default:
	}
}

func (b *loomBackend) run(ctx context.Context, source *mic.Source, sound *speaker.Driver, history time.Duration) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if !loomMicrophoneAllowed() {
		return errors.New("microphone unavailable")
	}
	// The local wake has already authorized this turn. Retain its first
	// words in RAM while the browser connects, but never transmit before
	// successful readiness or retain anything from before the wake.
	if !b.once {
		history = 0
	}
	frames, pre, unlisten := source.ListenHistory("loom-duplex", min(history, mic.Confirming))
	defer unlisten()
	loomDirectionAt.Store(0)
	loomDirectionBits.Store(math.Float64bits(0.5))
	queue := make(chan []int16, loomStartupFrames)
	for i := len(pre) % 320; i+320 <= len(pre); i += 320 {
		loomEnqueue(queue, pre[i:i+320])
	}
	collected := make(chan struct{})
	go func() {
		defer close(collected)
		defer cancel()
		for {
			select {
			case <-ctx.Done():
				return
			case frame, ok := <-frames:
				if !ok || !loomMicrophoneAllowed() {
					return
				}
				// Don't aim the light at the Echo's own loudspeaker.
				if LoomCue() == 2 && loomAudible(frame) {
					if pos, ok := source.StereoFacing(); ok {
						prev, strength := LoomDirection()
						target := 0.5 + 0.5*pos
						if strength == 0 {
							prev = target
						}
						loomDirectionBits.Store(math.Float64bits(prev*0.68 + target*0.32))
						loomDirectionAt.Store(time.Now().UnixNano())
					}
				}
				loomEnqueue(queue, frame)
			}
		}
	}()
	defer func() { cancel(); <-collected }()
	dialer := net.Dialer{Timeout: 5 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", loomAddress)
	if err != nil {
		return err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	if err := loomHandshakeMode(conn, b.once); err != nil {
		return err
	}
	if !loomMicrophoneAllowed() {
		return errors.New("microphone unavailable")
	}

	if ctx.Err() != nil || !loomCue.CompareAndSwap(1, 2) {
		return context.Canceled
	}
	slog.Info("loom duplex ready", "startup_frames", len(queue), "single_request", b.once)
	uplinkDone := make(chan struct{})
	go func() {
		defer close(uplinkDone)
		defer cancel()
		for {
			select {
			case <-ctx.Done():
				return
			case frame := <-queue:
				if ctx.Err() != nil || !loomMicrophoneAllowed() {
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
			if loomAudible(pcm) {
				loomReplyAt.Store(time.Now().UnixNano())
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
