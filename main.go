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

// A bubble on the page: its background picture and where its words go, as parts of the screen. The
// boxes sit inside the bubbles tools/draw.py draws; move both together.
type bubble struct {
	image string
	box   [4]float64
	ink   string
}

var (
	heard    = bubble{"listen", [4]float64{0.075, 0.315, 0.45, 0.37}, "#7de38e"}
	thinking = bubble{"think", [4]float64{0.31, 0.205, 0.18, 0.105}, "#7de38e"}
	reply    = bubble{"reply", [4]float64{0.075, 0.315, 0.45, 0.37}, "#e6ffe9"}
)

const (
	font = "gomono"
	// linger is how long the answer stays up once the turn is over.
	linger = 6 * time.Second
	// dotsEvery is how fast the thinking bubble's dots fill in.
	dotsEvery = 350 * time.Millisecond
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
	dots := time.NewTicker(dotsEvery)
	defer dots.Stop()
	var closeAt <-chan time.Time
	state, n := addonapi.VoiceIdle, 0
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
			state = v.State
			closeAt = nil
			var err error
			switch v.State {
			case addonapi.VoiceListening:
				err = p.show(ctx, heard, v.Heard)
			case addonapi.VoiceThinking:
				n = 0
				err = p.show(ctx, thinking, dotWords(n))
			case addonapi.VoiceReplying:
				err = p.show(ctx, reply, v.Reply)
			case addonapi.VoiceIdle:
				closeAt = time.After(linger)
			}
			if err != nil {
				log.Printf("page for %s: %v", v.State, err)
			}
		case <-dots.C:
			if state == addonapi.VoiceThinking {
				n++
				if err := p.words(ctx, dotWords(n)); err != nil {
					log.Printf("dots: %v", err)
				}
			}
		case <-closeAt:
			closeAt = nil
			if err := c.CloseScreen(ctx); err != nil {
				log.Printf("close: %v", err)
			}
		}
	}
}

// dotWords is the thinking bubble's dots, one to three filling in, then again.
func dotWords(n int) string {
	k := n%3 + 1
	return strings.TrimSpace(strings.Repeat("■ ", k) + strings.Repeat("  ", 3-k))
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
	scene := addonapi.Canvas(background, font,
		addonapi.CanvasSlot("words", b.box[0], b.box[1], b.box[2], b.box[3], text(b, words), b.ink))
	if err := p.c.SetScene(ctx, "page", scene); err != nil {
		return err
	}
	p.on = b
	return nil
}

func (p *pager) words(ctx context.Context, words string) error {
	return p.c.PatchScene(ctx, "page", "words", text(p.on, words))
}

func text(b bubble, words string) addonapi.Block {
	if words == "" {
		words = " " // a text block needs words; a space keeps the bubble empty
	}
	t := addonapi.Block{Type: addonapi.BlockText, Text: words, Size: addonapi.SizeTitle, Bold: true, MaxLines: 5}
	if b == thinking {
		t.Align = "center"
	}
	return t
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
