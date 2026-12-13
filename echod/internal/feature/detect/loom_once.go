package detect

import (
	"context"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/feature/mute"
	"github.com/HuskerMinion/techo5/echod/internal/feature/phone"
	"github.com/HuskerMinion/techo5/echod/internal/feature/ring"
	"github.com/HuskerMinion/techo5/echod/internal/feature/takes"
	"github.com/HuskerMinion/techo5/echod/internal/feature/talkback"
	"github.com/HuskerMinion/techo5/echod/internal/feature/voice"
	"github.com/HuskerMinion/techo5/echod/internal/lib/wake"
)

const loomOnceThreshold = 0.90
const loomOnceEnabled = "/data/techo5-linux/loom-once.enabled"

func loomStopThreshold(saved float64) float64 {
	if saved >= 1 {
		return saved
	}
	return min(saved, 0.55)
}

func loomOnceModel(models []wake.Model) (wake.Model, bool) {
	m, ok := wake.Find(models, "loom_once")
	return m, ok && m.Kind == wake.KindMicroWakeWord && strings.EqualFold(strings.TrimSpace(m.Phrase), "Loom")
}

func loomOnceAllowed() bool {
	if !voice.LoomEnabled() || voice.LoomVideoQuiet() || voice.LoomCue() != 0 || voice.Get().Busy() ||
		phone.Get().Busy() || talkback.Get().Busy() || takes.Get().Holding() || ring.IsSounding() {
		return false
	}
	muted, err := mute.Get().Muted()
	return err == nil && !muted
}

func (d *Detect) loomOnceHeard() {
	if _, err := os.Stat(loomOnceEnabled); err != nil || !loomOnceAllowed() {
		return
	}
	at := time.Now()
	time.AfterFunc(300*time.Millisecond, func() {
		if _, err := os.Stat(loomOnceEnabled); err != nil || !loomOnceAllowed() {
			return
		}
		slog.Info("local Loom single request")
		voice.Get().WokeAt(voice.LoomOnceSlot, at)
	})
}

func (d *Detect) followLoomOnce(ctx context.Context) {
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	defer d.engine.Clear(voice.LoomOnceSlot)
	var retry time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_, loaded := d.engine.Loaded(voice.LoomOnceSlot)
			_, enabled := os.Stat(loomOnceEnabled)
			m, ok := loomOnceModel(d.library().Ours())
			if enabled != nil || !voice.LoomEnabled() || !ok {
				if loaded {
					d.engine.Clear(voice.LoomOnceSlot)
				}
				continue
			}
			if loaded || time.Now().Before(retry) {
				continue
			}
			retry = time.Now().Add(5 * time.Second)
			if err := d.engine.Use(voice.LoomOnceSlot, m); err != nil {
				slog.Warn("single request wake model unavailable", "err", err)
			}
		}
	}
}
