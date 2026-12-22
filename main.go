// techo5-cat is a TECHO5 add-on: a pixel cat that listens, thinks and answers on the screen while
// somebody talks to the device, with the words in speech bubbles.
//
// The cat is a turn look laid over the add-on's own full-screen page. The page is a canvas: a bubble
// drawn as its background picture (assets/page, from tools/draw.py) and one text slot inside it, filled
// with the words heard or the answer as the voice events bring them. The device brings a page up only in
// answer to somebody, so a Home Assistant automation calls the "show" command when a turn opens.
package main

import (
	"context"
	"embed"
	"fmt"
	"log"
	"os"
	"path"
	"strings"
	"time"

	"github.com/HuskerMinion/techo5/echod/pkg/addonapi"
)

//go:embed assets/turn/*.png assets/page/*.png
var assets embed.FS

var version = "dev"

// A bubble on the page: its background picture, the ink of its words, and whether it has the thinking
// dots too.
type bubble struct {
	image string
	ink   string
	dots  bool
}

var (
	heard    = bubble{"listen", "#7de38e", false}
	thinking = bubble{"think", "#7de38e", true} // the words heard stay up, with the dots above them
	reply    = bubble{"reply", "#e6ffe9", false}
)

// Where the words and the dots go, as parts of the screen: inside the bubbles tools/draw.py draws, so
// move both together.
var (
	wordsBox = [4]float64{0.075, 0.315, 0.45, 0.37}
	dotsBox  = [4]float64{0.33, 0.07, 0.16, 0.11}
)

const (
	font = "gomono"
	// linger is how long the answer stays up once the turn is over.
	linger = 6 * time.Second
	// dotsEvery is how fast the thinking bubble's dots fill in.
	dotsEvery = 350 * time.Millisecond
	// cursorEvery is how fast the cursor blinks in the listening bubble before the words come.
	cursorEvery = 500 * time.Millisecond
	// putEvery keeps frame and image puts under the daemon's 20 requests a second.
	putEvery = 100 * time.Millisecond
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "-version" {
		fmt.Println(version)
		return
	}
	log.SetFlags(0)
	if err := run(context.Background()); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context) error {
	c, err := addonapi.Dial(ctx, "")
	if err != nil {
		return err
	}
	defer c.Close()
	// Frames, pack, images and scene go with the connection: put them all after every hello.
	if err := putLook(ctx, c); err != nil {
		return fmt.Errorf("the cat's look: %w", err)
	}
	p := &pager{c: c}
	if err := p.show(ctx, reply, ""); err != nil {
		return fmt.Errorf("the page: %w", err)
	}
	log.Printf("techo5-cat %s ready", version)

	voice := c.WatchVoice()
	var dots, cursor ticker
	defer dots.stop()
	defer cursor.stop()
	var closeAt <-chan time.Time
	n, lit := 0, false
	for {
		select {
		case <-c.Done():
			return c.Err()
		case ev, ok := <-c.Events():
			if !ok {
				return c.Err()
			}
			p.event(ctx, ev)
		case v, ok := <-voice:
			if !ok {
				return c.Err()
			}
			closeAt = nil
			if v.State != addonapi.VoiceThinking {
				dots.stop()
			}
			if v.State != addonapi.VoiceListening || v.Heard != "" {
				cursor.stop()
			}
			var err error
			switch v.State {
			case addonapi.VoiceListening:
				// The words come only once they are all heard, mostly with thinking: until then a
				// cursor blinks in the bubble, so it does not stand empty.
				words := v.Heard
				if words == "" {
					if !cursor.running() {
						lit = true
						cursor.start(cursorEvery)
					}
					words = cursorWords(lit)
				}
				err = p.show(ctx, heard, words)
			case addonapi.VoiceThinking:
				// The words heard come with thinking more often than with listening: keep them up.
				if !dots.running() {
					n = 0
					dots.start(dotsEvery)
				}
				err = p.show(ctx, thinking, v.Heard)
			case addonapi.VoiceReplying:
				err = p.show(ctx, reply, v.Reply)
			case addonapi.VoiceIdle:
				closeAt = time.After(linger)
			}
			if err != nil {
				log.Printf("page for %s: %v", v.State, err)
			}
		case <-cursor.c:
			lit = !lit
			if err := p.words(ctx, cursorWords(lit)); err != nil {
				log.Printf("cursor: %v", err)
			}
		case <-dots.c:
			n++
			if err := p.c.PatchScene(ctx, "page", "dots", dotsText(n)); err != nil {
				log.Printf("dots: %v", err)
			}
		case <-closeAt:
			closeAt = nil
			if err := c.CloseScreen(ctx); err != nil {
				log.Printf("close: %v", err)
			}
		}
	}
}

// cursorWords is the listening bubble's cursor, lit or not.
func cursorWords(lit bool) string {
	if lit {
		return "█"
	}
	return ""
}

// dotWords is the thinking bubble's dots, one to three filling in, then again.
func dotWords(n int) string {
	k := n%3 + 1
	return strings.TrimSpace(strings.Repeat("■ ", k) + strings.Repeat("  ", 3-k))
}

func dotsText(n int) addonapi.Block {
	return addonapi.Block{Type: addonapi.BlockText, Text: dotWords(n), Size: addonapi.SizeTitle, Bold: true, Align: "center"}
}

// ticker ticks only while it runs: the dots move only while Home Assistant thinks.
type ticker struct {
	t *time.Ticker
	c <-chan time.Time // nil while stopped, so a select on it waits forever
}

func (k *ticker) start(every time.Duration) { k.t = time.NewTicker(every); k.c = k.t.C }
func (k *ticker) running() bool             { return k.t != nil }
func (k *ticker) stop() {
	if k.t != nil {
		k.t.Stop()
		k.t, k.c = nil, nil
	}
}

// pager keeps the page's scene: which bubble is up, so new words only patch its text.
type pager struct {
	c  *addonapi.Client
	on bubble
}

// The page's background, one image: a full-screen picture takes half of the add-on's 8 MB of images,
// so each bubble replaces the last under this name rather than all three being kept.
const background = "bubble"

func (p *pager) show(ctx context.Context, b bubble, words string) error {
	if p.on == b {
		return p.words(ctx, words)
	}
	data, err := assets.ReadFile("assets/page/" + b.image + ".png")
	if err != nil {
		return err
	}
	if _, err := p.c.PutImage(ctx, background, data); err != nil {
		return fmt.Errorf("%s: %w", b.image, err)
	}
	if err := p.c.SetScene(ctx, "page", scene(b, words)); err != nil {
		p.on = bubble{} // the picture is the new one, the slots the old: set the whole scene next time
		return err
	}
	p.on = b
	return nil
}

func scene(b bubble, words string) addonapi.Block {
	slots := []addonapi.Slot{addonapi.CanvasSlot("words", wordsBox[0], wordsBox[1], wordsBox[2], wordsBox[3], text(words), b.ink)}
	if b.dots {
		slots = append(slots, addonapi.CanvasSlot("dots", dotsBox[0], dotsBox[1], dotsBox[2], dotsBox[3], dotsText(0), b.ink))
	}
	return addonapi.Canvas(background, font, slots...)
}

func (p *pager) words(ctx context.Context, words string) error {
	return p.c.PatchScene(ctx, "page", "words", text(words))
}

func text(words string) addonapi.Block {
	if words == "" {
		words = " " // a text block needs words; a space keeps the bubble empty
	}
	return addonapi.Block{Type: addonapi.BlockText, Text: words, Size: addonapi.SizeTitle, Bold: true, MaxLines: 5}
}

// event answers the show command by bringing the page up: the device allows that only in answer to
// somebody, which a command called from Home Assistant is.
func (p *pager) event(ctx context.Context, ev addonapi.Event) {
	if ev.Event != addonapi.EventCommand {
		return
	}
	var ce addonapi.CommandEvent
	if err := ev.Decode(&ce); err != nil {
		log.Printf("command: %v", err)
		return
	}
	ok, why := true, ""
	if ce.Command != "show" {
		ok, why = false, "no such command"
	} else if err := p.c.OpenScreen(ctx); err != nil {
		ok, why = false, err.Error()
		log.Printf("open: %v", err)
	}
	if ce.Call != 0 {
		if err := p.c.ReplyCommand(ctx, ce.Call, ok, why); err != nil {
			log.Printf("reply: %v", err)
		}
	}
}

// putLook puts the cat's frames and the turn pack that plays them over the page, on the right.
func putLook(ctx context.Context, c *addonapi.Client) error {
	names, err := assets.ReadDir("assets/turn")
	if err != nil {
		return err
	}
	for _, f := range names {
		b, err := assets.ReadFile(path.Join("assets/turn", f.Name()))
		if err != nil {
			return err
		}
		if _, err := c.PutTurnFrame(ctx, strings.TrimSuffix(f.Name(), ".png"), b); err != nil {
			return fmt.Errorf("%s: %w", f.Name(), err)
		}
		time.Sleep(putEvery)
	}
	return c.SetTurnPack(ctx, lookPack())
}

// lookPack is the cat's turn look: laid over the page, on the right, with nothing shaded behind it.
func lookPack() addonapi.TurnPack {
	listen := make([]string, 12)
	for i := range listen {
		listen[i] = "listen"
	}
	listen[11] = "blink" // a blink every three seconds
	none := 0.0
	return addonapi.TurnPack{
		Place: "beside",
		Over:  addonapi.TurnOverPage,
		Shade: &none,
		At:    &addonapi.TurnAt{X: 0.765, Y: 0.52, Size: 0.66},
		Phases: map[string]addonapi.TurnPhase{
			addonapi.TurnListening: {Frames: listen, FPS: 4},
			addonapi.TurnThinking:  {Frames: []string{"think", "think_o"}, FPS: 2},
			addonapi.TurnReplying:  {Frames: []string{"reply_face"}, FPS: 1, Loud: []string{"mouth_0", "mouth_1", "mouth_2", "mouth_3"}},
			addonapi.TurnDone:      {Frames: []string{"happy", "wink", "happy"}, FPS: 3, Once: true},
			addonapi.TurnFailed:    {Frames: []string{"sad"}, FPS: 1},
		},
	}
}
