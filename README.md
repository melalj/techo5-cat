# techo5-cat

A [TECHO5](https://github.com/HuskerMinion/techo5) add-on for the Echo Show: a green pixel cat that
listens, thinks and answers on the screen while you talk to the device, with the words in speech
bubbles.

| Phase | The cat | The bubble |
| --- | --- | --- |
| listening | round eyes, a blink every 3 s | hollow, pointing down toward you; a cursor blinks until the words come |
| thinking | one eye squinting, then an "o" mouth | the words heard stay up; a small bubble of dots above them, joined to the cat by two dots |
| replying | its mouth follows the voice, in 4 sizes | solid, white words, pointing at the cat |
| done | happy eyes, a wink | the answer stays 6 s, then the page goes |
| failed | grumpy | |

## How it works

- The cat is a turn look (`turn.style`) laid over the add-on's own page (`"over": "page"`), on the
  right of the screen.
- The page is a full-screen canvas (`screen.full`, `"looks": true`): one bubble picture as its
  background and one text slot inside it, in the device's `gomono` font. The words come from the voice
  events (`voice.events`, `voice.transcripts`); the device draws none of its own under this look.
- The device brings an add-on's page up only in answer to somebody, so a Home Assistant automation
  calls the add-on's `show` command when a turn opens (below).

## What it asks for

`voice.transcripts` hands the add-on the words of every turn and every answer. It uses them only to
draw them in the bubble: it keeps nothing, writes nothing and opens no network connection (`"ports":
[]`).

## Setup

1. Install it from the Add-ons card of the device's setup page.
2. Set **Turn screen** to its look.
3. Add this automation in Home Assistant, with your satellite and the device's ESPHome name:

   ```yaml
   alias: "Cat: open its page when a turn starts"
   triggers:
     - trigger: state
       entity_id: assist_satellite.living_room_satellite_assist
       to: listening
   actions:
     - action: esphome.living_room_addon_command
       data:
         addon: techo5-cat
         command: show
         args: "{}"
   mode: single
   ```

Without the automation the cat still shows, over the clock, with no bubbles.

## Build and test

```sh
python3 tools/draw.py assets   # the cat's frames and the three bubbles, from ASCII art in the script
./build.sh                      # bin/techo5-cat-arm, -arm64, addon.json, SHA256SUMS
```

TECHO5's fake daemon runs it on a computer and draws the page as a Show 8 would:

```sh
cd techo5/echod
go run ./cmd/techo5-addon-fake -manifest ../../techo5-cat/addon.json -png /path/page.png -- ../../techo5-cat/bin/techo5-cat
# then type: command show, voice listening, voice heard ..., voice thinking, voice reply ..., voice replying, voice idle
```

The bubbles are drawn for 1280 by 800, a Show 8's screen; a Show 5's wider screen crops them.
