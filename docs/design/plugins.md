# Plugins

Status: approved on 2026-12-02, texts included. Built on
2026-12-02; see "As built" at the end. Changed the same day:
no plugin values on the KB7 for now (see "As built").

## Intent

The goal is game data on the buttons (first Star Citizen: shields,
quantum, health; also the time and CPU, GPU and RAM use), and later other
games, without building each game into Commander, and so that users can
add programs of their own. The Star
Citizen plugin is made in its own session after this design.

## What a plugin can do (decided)

1. Send text with an optional icon or a picture for a DisplayPad button.
   When the button is pressed, the plugin can act (for instance start an
   action in the game).
2. Drive the lighting: switch named signals on and off that lighting layers
   follow, as a key or a screen button switches them today. Commander stays
   the only one that talks to a device.

Not: adding devices. Devices stay in Commander with its hardware rules.

## Approaches

- **A. Commander starts the plugin and they talk over its standard input
  and output** (chosen): language of the plugin free, no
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
until the user switches it on in Settings; switching on shows the
question below once per plugin.

### The conversation

One JSON object per line, both ways, UTF-8. Commander to plugin:

- `{"hello": {"commander": "v0.2.0-beta.1", "protocol": 1}}` at start.
- `{"pressed": {"value": "<id>", "button": "<device>/<game profile>/<place>"}}`
  and `{"released": ...}` for a button that shows a plugin value.
- `{"action": {"id": "<id>"}}` when a Plugin action step runs.

Plugin to Commander:

- `{"hello": {"protocol": 1, "values": [{"id": "shields", "name": "Shields"}], "actions": [{"id": "gear", "name": "Landing gear"}], "signals": [{"id": "shields_low", "name": "Shields low"}]}}`
  once at start: what it offers, with names as the user sees them.
- `{"value": {"id": "shields", "text": "74", "color": "#ff3030"}}` or with
  `"picture": "<path to a PNG>"` in place of the text. With text, send an
  optional icon id in `symbol`. Both forms can carry `color` and a number with
  `unit`, `min` and `max`.
- `{"signal": {"id": "shields_low", "on": true}}`.
- `{"log": "text"}` for Commander's log.

Commander redraws a button only when its value changed, and at most 4 times
a second per button (the DisplayPad takes a picture in 15 ms; the KB7's
picture upload is slower and is drawn at most once a second). Unknown
messages are logged once and ignored. A plugin that writes something that
is not JSON, or exits, is stopped, logged, and started again after 5 s, at
most 3 times in 5 minutes; after that it stays stopped with its status.

### Buttons

A button can show a text, a plugin value, or a picture; only a device that can
show values offers the plugin's (the DisplayPad). For a plugin value the file
keeps the plugin, the value, and a text with `{value}` in it (default
`{value}`). On the Buttons page a menu with search offers the values, and the
text is what stands before and after the value. Commander draws it with the
button's color (or the plugin's color when it gives one), title place, size
and font. A value's `symbol` can replace any icon from that plugin on the
button. A plugin picture takes the whole button. Without an answer from
the plugin the button shows its text with `{value}` as `-`.

A new step "Plugin action": the plugin and one of its actions.

### Lighting

A plugin signal is a status light in the sense of the lighting's `state` layer, stored as
`<plugin>.<signal>`; a status light can name it. While the plugin is off or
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
| Status | Running, Stopped, Off, Could not start. The reason is in the log. |
| Status of a plugin whose files changed | Off. The plugin's files changed since you switched it on. Switch it on again if you trust the new files. |
| Question when switching on | Switch on the plugin "<name>"? It is a program that runs on this PC with your rights, started by Commander. Only switch on plugins you trust. |
| Before the second sentence of that question, when the user allowed other files of the plugin before | The plugin's files changed since you switched it on. |
| Question buttons | Switch on, Cancel |
| What a button shows | Text / Plugin / Picture |
| Hint at a text the page can't split | {value} is replaced by the plugin's value. |
| Step | Plugin action |
| Step fields | Plugin, Action |
| A plugin that is off, on a button | <plugin> is off. |
| Status lights | the plugin's signals listed under a heading with the plugin's name (for instance "Star Citizen", then "Shields low"), not prefixed on every line |

## Open for the implementation

The process handling on Windows (start hidden, stop with Commander), the
line reader, the drawing rate limits, the editor parts, and the tests (a
fake plugin program that the tests start).

## As built

- **Package `internal/plugin`.** A plugin's id is its folder's name: 1 to
  64 letters, digits, `-` and `_` (the same rule for value, action and
  signal ids), so that `<plugin>.<signal>` and the step text
  `plugin <plugin> <action>` read back without doubt. The program must lie
  inside the plugin's folder, as plugin.toml says ("relative to this
  folder"); unknown keys in plugin.toml are an error.
- **Which plugins are on** is kept in `plugins/settings.toml`
  (`[plugin.<id>] on, asked`), written only by `internal/plugin`, to a
  temporary file renamed over it. `asked` is set when the user answers
  the question with Switch on; Cancel leaves the plugin off and the
  question is asked again next time.
- **The process** runs with `os/exec`, its folder as working directory,
  and on Windows `HideWindow` with `CREATE_NO_WINDOW`; on Linux it starts
  the same way. Its standard error goes to Commander's log. Switching off,
  and Commander ending, close its input; it is killed when it has not
  ended 2 s later.
- **The line reader** takes at most 64 KiB a line; a longer line counts as
  output that is not JSON. A value's text is cut at 64 characters, names at
  64, a log line kept for Settings at 200. A picture outside the plugin's
  folder (links followed) is refused and the value stays; a color that is
  not `#rrggbb` is ignored. Messages to a plugin wait in a queue of 64; more
  are dropped with one log line.
- **Restart rule**: after an exit or bad output the plugin waits 5 s and is
  started again, at most 3 times in 5 minutes; then it stays Stopped, or
  "Could not start. The reason is in the log." when it never sent its
  hello. Switching it off and on starts it again. Values and signals are
  dropped while it does not run, so buttons show `-` and signals are off.
- **Buttons.** The files of `displaypad/` keep `plugin`, `plugin_value`
  and `plugin_text` per button (the KB7's layouts refuse them, see
  below); such a button needs no
  step. `plugin.Manager.Fill` turns it into what is drawn: the text with
  the value (or `-`), "<plugin name> is off." while the plugin is off or
  not found, the plugin's color, or its picture in place of the drawing.
  With text, `symbol` names a PNG in the plugin's `symbols/` folder. Its id
  can be absent from the hello. Commander checks it once per run with the
  same limits as the menu icons. A missing or unreadable symbol leaves the
  button's saved icon in place, as does leaving the field out. Commander
  recognizes a copy by its lowercase name `<plugin>-<id>.png`, including
  the numbered copies starting at `-2.png`. An icon change alone updates
  the DisplayPad and the window through the value and `plugin.Live`.
  A text that does not fit at the button's title size is drawn small,
  then cut (`picture.TitleFits`).
- **A value without its text (2026-12-26).** The switch "Show the value as text" in
  step 2 of the popup is on unless the user turns it off. Off, `plugin_text` is an
  empty text in the file; a missing one still means `{value}`. No earlier version
  wrote an empty one: it left the line out. `Fill` then draws no text, also not
  "<plugin name> is off.", and keeps the value's color, symbol and picture. The window
  always gets the text itself: `control` turns a missing one into `{value}`. As with
  any new button that has no text, a new button with the switch off needs an icon
  before it can be saved. v0.3.0-beta.3 shows the value on such a button again.
- **A dimmed icon while the state isn't known (2026-12-26).** A plugin's fixed icon is
  often the same drawing as its icon for "on", so without a value a button with only an
  icon looked as if it was on. `Fill` sets `Dim` when the button's icon comes from the
  plugin and there is no value, or one with an empty text and no symbol. Only the icon
  is dimmed, to 40% of its strength (`dimPercent` in `picture`); the frame and the text
  stay as they are. At the real size of a key, blue and red icons were hard to make
  out at 33%, and a white one still looked on at 50%. Icons a user chose elsewhere,
  buttons without a value and pictures are never dimmed.
- **No plugin values on the KB7 (decided on 2026-12-02).**
  As first built, a changed value reached the KB7 through
  `supervisor.Redraw`, the Apply that a save of a picture uses (`run`
  never uploads: an upload must never be interleaved with the lighting
  stream), at most once a second. It was then decided to keep live
  values off the KB7 for now, while the KB7 is still in development and
  not tested enough for live values on its screen: on the KB7 every
  changed value runs such an apply,
  which pauses the lighting and touches and writes to the keyboard, and
  the KB7's command channel is fragile during play. So the KB7's
  Buttons page doesn't offer "Plugin" (`can: { value: false }` in the
  description of the device); a KB7 layout button with
  `plugin`, `plugin_value` or `plugin_text` is refused by `layout.Load`
  and `layout.CheckButton` with the field error `plugin` "a KB7 button
  can't show a plugin value"; a button moved or copied to the KB7 leaves
  its plugin value behind, as a status light the target lacks (see
  `move-and-copy-buttons.md`); and
  `supervisor.Redraw`, its rate limit, `State.Redraw`, the state's
  `pluginRedraw` and the KB7's `pressed` and `released` are gone. Plugin
  action steps stay on KB7 buttons (they write nothing to the keyboard),
  and so do signals in the KB7's lighting.
- **The DisplayPad** draws a changed key itself, at most 4 times a second
  per key (`displaypad.KeyGap`).
- **Presses**: `pressed` and `released` carry the button as
  `displaypad/<game profile>/<position>`.
- **Lighting**: `light.IsSignal` takes a status light named `<id>.<id>` as a
  plugin signal; the engine gives it the signal's value before every frame
  (`run.Deps.Signals`), whatever its start value or toggle. The simple and
  the advanced lighting view offer the signals in a list next to a status light's
  name, under each plugin's name ("Choose" first, as other lists there).
- **Settings**: the Plugins section is the one card of the tab Plugins; the switch reads On
  or Off next to the plugin's name, with the status and the last log line
  under it, and the question shows under the plugin with Switch on and
  Cancel, the focus on Cancel. Opening Settings has Commander look for
  plugins again.
- **A plugin that Commander turned off itself (2026-12-26)**, because its files changed
  or because it needs a new yes, puts the dot of Updates on the icon of Settings and
  on the name of the Plugins tab, both by the same rule. Settings still opens on the tab
  used last. The dot pulses three times when it appears, as the warning triangle does, and stays still with
  reduced motion. It goes when the plugin is turned on. Once the status under its name
  in Settings was in view in full, it goes when the Plugins tab is left (another tab,
  another page, or the window closed), so the tabs don't move while that tab is read. Seen counts for
  those files only: the window sends
  back the fingerprint it got (`pluginSeen`), and `plugins/settings.toml` keeps it
  (`seen`), so the dot stays away after a restart and comes back when the files change
  again. Turning the plugin on or off removes it. Commander reads the files again when
  the window opens and on every visit of Settings. When `pluginSeen` fails, the window
  says nothing: the dot stays and the log has the reason. A button's settings also say
  why the plugin is off; the sentences are in `docs/UI-TEXT.md`, Errors.
- **After v0.3.0-beta.3** the messages got optional fields for a menu, the number
  behind a value, icons by id, the list of what is in view and dangerous actions
  that a button has to be held for. They are in `docs/PLUGINS.md`, "New in the
  next version"; the reasons are in `docs/code/plugin.md` and
  `docs/code/action.md`.
