# Plugins

Status: approved by the owner on 2026-12-02, texts included. Not built.

## Intent

The owner wants game data on his buttons (first Star Citizen: shields,
quantum, health; also the time and CPU, GPU and RAM use), and later other
games, without building each game into Commander, and so that players can
add programs of their own (his words: "zodat later ook andere games als
plugin met dergelijke functionaliteiten toegevoegd kunnen worden en het ook
voor gebruikers mogelijk wordt eigen programma's toe te voegen"). The Star
Citizen plugin is made in its own session after this design.

## What a plugin can do (decided by the owner)

1. Fill and work buttons: give values, text or a picture for buttons of the
   KB7 and the DisplayPad, and be told when such a button is pressed, so it
   can act (for instance start an action in the game).
2. Drive the lighting: switch named signals on and off that lighting layers
   follow, as a key or a screen button switches them today. Commander stays
   the only one that talks to a device.

Not: adding devices. Devices stay in Commander with its hardware rules.

## Approaches

- **A. Commander starts the plugin and they talk over its standard input
  and output** (chosen by the owner): language of the plugin free, no
  network port, the plugin ends with Commander, a plugin that stops is
  started again.
- **B. A local port that plugins connect to** (for advanced users, later,
  as an addition): a plugin can then be a program that runs by itself. Needs
  a port, permission and more care; not in this design.
- C. Plugins inside Commander (scripts, DLLs): rejected, a fault in a plugin
  would take Commander down, and Go plugins do not work on Windows.

## Design

### A plugin on disk

`plugins/<name>/plugin.toml` in the configuration folder:

```toml
name = "Star Citizen"
program = "sc-plugin.exe"   # relative to this folder
args = []
```

Commander ships no plugins of its own in this step. Every plugin is off
until the player switches it on in Settings; switching on shows the
question below once per plugin.

### The conversation

One JSON object per line, both ways, UTF-8. Commander to plugin:

- `{"hello": {"commander": "v0.2.0-beta.1", "protocol": 1}}` at start.
- `{"pressed": {"value": "<id>", "button": "<device>/<game profile>/<place>"}}`
  and `{"released": ...}` for a button that shows a plugin value.
- `{"action": {"id": "<id>"}}` when a Plugin action step runs.

Plugin to Commander:

- `{"hello": {"protocol": 1, "values": [{"id": "shields", "name": "Shields"}], "actions": [{"id": "gear", "name": "Landing gear"}], "signals": [{"id": "shields_low", "name": "Shields low"}]}}`
  once at start: what it offers, with names as the player sees them.
- `{"value": {"id": "shields", "text": "74", "color": "#ff3030"}}` or with
  `"picture": "<path to a PNG>"` in place of the text; `color` optional.
- `{"signal": {"id": "shields_low", "on": true}}`.
- `{"log": "text"}` for Commander's log.

Commander redraws a button only when its value changed, and at most 4 times
a second per button (the DisplayPad takes a picture in 15 ms; the KB7's
picture upload is slower and is drawn at most once a second). Unknown
messages are logged once and ignored. A plugin that writes something that
is not JSON, or exits, is stopped, logged, and started again after 5 s, at
most 3 times in 5 minutes; after that it stays stopped with its status.

### Buttons

The button editor (KB7 and DisplayPad) gets a choice "Shows": the title, as
today, or a plugin value. For a plugin value: the plugin, the value, and a
text with `{value}` in it (default `{value}`). Commander draws it with the
button's colour (or the plugin's colour when it gives one), title place, size
and font. A plugin picture replaces the drawn picture. Without an answer from
the plugin the button shows its text with `{value}` as `-`.

A new step "Plugin action": the plugin and one of its actions.

### Lighting

A plugin signal is a state in the sense of the lighting's "state" layer, stored as
`<plugin>.<signal>`; a state layer can name it. While the plugin is off or
stopped its signals are off.

### Settings

A Plugins section in Settings: each plugin found in `plugins/`, with a switch,
its status and its last log line.

## Texts (approved)

| Place | Text |
|---|---|
| Settings heading | Plugins |
| No plugins | No plugins found. A plugin is a folder in plugins\ in the configuration folder. |
| Switch | On / Off |
| Status | Running, Stopped, Off, Could not start: the reason is in the log. |
| Question when switching on | Switch on the plugin "<name>"? It is a program that runs on this PC with your rights, started by Commander. Only switch on plugins you trust. |
| Question buttons | Switch on, Cancel |
| Editor choice | Shows: Title / Plugin value |
| Editor fields | Plugin, Value, Text |
| Editor hint | {value} is replaced by the plugin's value. |
| Step | Plugin action |
| Step fields | Plugin, Action |
| A plugin that is off, on a button | <plugin> is off. |
| Lighting states | the plugin's signals listed under a heading with the plugin's name (for instance "Star Citizen", then "Shields low"), not prefixed on every line |

## Left to the builder

The process handling on Windows (start hidden, stop with Commander), the
line reader, the drawing rate limits, the editor parts, and the tests (a
fake plugin program that the tests start).
