package detect

import (
	"context"
	"log/slog"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/feature/phone"
	"github.com/HuskerMinion/techo5/echod/internal/feature/ring"
	"github.com/HuskerMinion/techo5/echod/internal/feature/takes"
	"github.com/HuskerMinion/techo5/echod/internal/feature/talkback"
	"github.com/HuskerMinion/techo5/echod/internal/feature/voice"
	"github.com/HuskerMinion/techo5/echod/internal/lib/wake"
)

// An owner-installed, calibrated model is required. Never repurpose the
// phone hang-up model or the ordinary Stop word.
const LoomFarewellSlot = lastCommandSlot + 1
const loomFarewellID = "bye_loom"
const loomFarewellEnabled = "/data/techo5-linux/loom-farewell.enabled"
const loomFarewellThreshold = 0.85

func loomFarewellModel(models []wake.Model, selected []string) (wake.Model, bool) {
	if slices.Contains(selected, loomFarewellID) {
		return wake.Model{}, false
	}
	m, ok := wake.Find(models, loomFarewellID)
	return m, ok && m.Kind == wake.KindMicroWakeWord && strings.EqualFold(strings.TrimSpace(m.Phrase), "Bye Loom")
}

// The local model is initially conservative during reply playback. The
// independently verified server recognizer handles overlapping speech.
func loomFarewellAllowed(cue int32, h heard) bool {
	return (cue == 1 || cue == 2) && h.turnOpen && h.phase == phone.Idle &&
		!h.talkBack && !h.ringing && !h.takes && !h.waiting
}

func (d *Detect) loomFarewellHeard() {
	st := phone.Get().State()
	h := heard{phase: st.Phase, waiting: st.Waiting, talkBack: talkback.Get().Busy(),
		ringing: ring.IsSounding(), takes: takes.Get().Holding(), turnOpen: voice.Get().Busy()}
	if _, err := os.Stat(loomFarewellEnabled); err != nil {
		return
	}
	if loomFarewellAllowed(voice.LoomCue(), h) && voice.Get().CancelLoom() {
		slog.Info("local Bye Loom closed duplex")
	}
}

// Poll outside the real-time audio loop; no additional model is loaded
// outside an explicitly active Loom turn. Missing models are harmless.
func (d *Detect) followLoomFarewell(ctx context.Context) {
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	defer d.engine.Clear(LoomFarewellSlot)
	var retry time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_, loaded := d.engine.Loaded(LoomFarewellSlot)
			if voice.LoomCue() == 0 {
				if loaded {
					d.engine.Clear(LoomFarewellSlot)
				}
				retry = time.Time{}
				continue
			}
			if _, err := os.Stat(loomFarewellEnabled); err != nil {
				if loaded {
					d.engine.Clear(LoomFarewellSlot)
				}
				continue
			}
			m, ok := loomFarewellModel(d.library().Ours(), chosenWakeWords())
			if !ok {
				if loaded {
					d.engine.Clear(LoomFarewellSlot)
				}
				continue
			}
			if loaded || time.Now().Before(retry) {
				continue
			}
			retry = time.Now().Add(2 * time.Second)
			if err := d.engine.Use(LoomFarewellSlot, m); err != nil {
				slog.Warn("local Bye Loom model unavailable", "err", err)
			}
		}
	}
}
