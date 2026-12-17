package main

import (
	"path"
	"strings"
	"testing"

	"github.com/HuskerMinion/techo5/echod/pkg/addonapi"
)

// The frames and the pack pass the checks a device makes, and every frame the pack names is embedded.
func TestLook(t *testing.T) {
	files, err := assets.ReadDir("assets/turn")
	if err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{}
	for _, f := range files {
		b, err := assets.ReadFile(path.Join("assets/turn", f.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := addonapi.TurnFrameDimensions(b); err != nil {
			t.Errorf("%s: %v", f.Name(), err)
		}
		have[strings.TrimSuffix(f.Name(), ".png")] = true
	}
	p := lookPack()
	if err := addonapi.ValidTurnPack(&p, nil); err != nil {
		t.Fatal(err)
	}
	for phase, ph := range p.Phases {
		for _, n := range append(append([]string{}, ph.Frames...), ph.Loud...) {
			if !have[n] {
				t.Errorf("%s names frame %q, which is not embedded", phase, n)
			}
		}
	}
}

// Each bubble's picture is embedded and its words fit a canvas slot.
func TestBubbles(t *testing.T) {
	for _, b := range []bubble{heard, thinking, reply} {
		if _, err := assets.ReadFile("assets/page/" + b.image + ".png"); err != nil {
			t.Error(err)
		}
		if err := addonapi.ValidCanvas(scene(b, "Je lance Silicon Valley."), addonapi.LookOptions{Width: 1280, Height: 800, Full: true}, nil); err != nil {
			t.Errorf("%s: %v", b.image, err)
		}
	}
	if got := dotWords(0); got != "■" {
		t.Errorf("dotWords(0) = %q", got)
	}
	if got := dotWords(2); got != "■ ■ ■" {
		t.Errorf("dotWords(2) = %q", got)
	}
}
