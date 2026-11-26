package main

import (
	"fmt"
	"os"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/layout"
	"github.com/HuskerMinion/techo5/echod/internal/lib/wake"
)

func run() error {
	models, err := wake.Installed(layout.ModelDir)
	if err != nil {
		return err
	}
	ids := []string{"hey_loom", "hey_jarvis"}
	for _, id := range ids {
		if _, ok := wake.Find(models, id); !ok {
			return fmt.Errorf("wake model missing: %s", id)
		}
	}
	store, err := config.Load(layout.StatePath)
	if err != nil {
		return err
	}
	if err := store.Update(func(c *config.Config) {
		for i, id := range ids {
			for len(c.Wake.Words) <= i {
				c.Wake.Words = append(c.Wake.Words, config.DefaultWakeWord())
			}
			slot := &c.Wake.Words[i]
			slot.ID = id
			slot.CallContact = ""
			slot.Realtime = false
			if slot.Threshold <= 0 {
				slot.Threshold = config.DefaultThreshold
			}
		}
		c.Wake.NoneChosen = false
		c.Wake.OnHA.Stream = false
		c.Wake.OnHA.Confirm = false
	}); err != nil {
		return err
	}
	fmt.Println("Native wake slots: hey_loom, hey_jarvis; local detection")
	return nil
}

func main() {
	if len(os.Args) != 2 || os.Args[1] != "--apply" {
		fmt.Fprintln(os.Stderr, "Usage: loom-wake-config --apply")
		os.Exit(2)
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
