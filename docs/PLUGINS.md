# Writing a plugin for Commander

A plugin is a program that Commander starts and talks to over its standard
input and output. It gives values that buttons of the DisplayPad show, is
told when such a button is pressed, carries out actions that a button's
"Plugin action" step asks for (on the KB7 and the DisplayPad), and
switches signals that status lights follow. It never talks to a device:
Commander draws, lights and sends everything itself, with its own
hardware rules. The KB7 shows no plugin values for now (see Buttons
below).

The language is free: anything that can read lines from standard input
and write lines to standard output will do. The design behind this is
[`design/plugins.md`](design/plugins.md).

Writing your plugin in Go? The
[Commander plugins](https://github.com/Bananenbaas/commander-plugins) page has a package
for this protocol.

Parts marked **New** come with the version of Commander after
v0.3.0-beta.3. You can leave all of them out: a plugin written for an
earlier version keeps working without a change, as long as it sends its
hello and lists every action in it. Commander no longer sends an action
that isn't in the hello. The new parts are together in
[New in the next version](#new-in-the-next-version).

## Installing and removing a plugin

In Settings, open Plugins and select Check now under Get plugins. Select
Install to get the newest version that works with your Commander. Commander
checks the list again before downloading and checks the package as it does
for an update. The plugin starts off. Turn it on and approve its files to
use it. Commander asks again even if you approved a copy of it before.

You can also put a plugin's folder in `plugins/` yourself. Each folder
name must be unique, even when you ignore uppercase and lowercase.

Select Remove and confirm to stop a plugin and move its whole folder to
`backup/removed-plugins/<id>/` in the configuration folder. The copy
replaces an earlier one. If the new copy has no files in its `data` folder,
Commander keeps the earlier `data` folder. If both have files in `data`,
or if you added or changed the earlier copy, that copy moves to
`backup/removed-plugins/<id>.2/`, or the next free number. Install brings
the saved `data` folder of `<id>/` back.
For an unlisted plugin, move the saved plugin folder back into `plugins/`
yourself. Commander forgets your permission, the previous version, and
your icon choice. Your buttons, steps, and status lights keep their settings.

## On disk

A plugin is a folder in `plugins/` of the configuration folder:

```
<configuration folder>/
  plugins/
    settings.toml          written by Commander: which plugins are on
    star-citizen/          the plugin's id is its folder's name
      plugin.toml
      sc-plugin.exe
      pictures/shield.png
      symbols/gear.png      new: icons, see Adding icons
```

The folder's name is the plugin's id: 1 to 64 letters `a` to `z`, `A` to
`Z`, digits, `-` and `_`. A folder with another name is not a plugin.

`plugin.toml`:

```toml
name = "Star Citizen"       # the name users see; the id when left out
program = "sc-plugin.exe"   # relative to this folder, and inside it
args = ["--quiet"]          # optional
```

Unknown keys are an error, so put nothing new in this file: an earlier
version of Commander then doesn't start your plugin. The program must lie inside the plugin's folder,
also after following links. Commander starts it:

- without a window (on Windows with `CREATE_NO_WINDOW`), with the plugin's
  folder as working directory;
- only while the user has turned the plugin on in Settings. Every
  plugin is off until then, and the first time Commander asks: "Turn on
  the plugin "<name>"? Commander will run this program with the same access to
  this PC that you have. Only turn on plugins you trust." The
  answer is kept with Commander's own settings, not in the configuration
  folder, together with a fingerprint of every file in the plugin's
  folder, and on Windows sealed for the Windows user who gave it. A yes
  in a configuration folder copied from someone else therefore counts for
  nothing (see below for the one exception when upgrading);
- only while its files are the files the user said yes to. Before every
  start Commander fingerprints the plugin's folder again; when any file
  was added, changed or removed since, the plugin is not started and is
  off until the user turns it on again, which asks again. Until then
  its status in Settings reads "Off. The plugin's files changed since you
  turned it on. Turn it on again if you trust the new files." This
  stays after Commander restarts, as the yes is kept and the check before
  the start refuses the files again; turning the plugin off makes it
  plain Off.

The fingerprint covers every file in the plugin's folder and its
subfolders, `plugin.toml` included, except:

- a folder named `data` directly in the plugin's folder (in any letter
  case). This is the one place where a plugin may write while it runs,
  such as a cache or its state. Keep no code there: Commander does not
  check it, and a `program` in `plugin.toml` that lies in this folder is
  refused, so the plugin does not start (its arguments may still name
  files there). Writing anywhere else in the plugin's folder, such as a
  Python `__pycache__` folder, makes the plugin ask again at its next
  start;
- `desktop.ini` and `Thumbs.db`, which Windows Explorer makes.

A plugin folder that holds a link or a junction, more than 10000 files or
more than 256 MiB cannot be fingerprinted, and the plugin does not start.
While Commander fingerprints a plugin just before starting it, on Windows
its files cannot be changed, renamed or removed.

`plugins/settings.toml` is Commander's own file. It says only which
plugins are turned on; it allows nothing by itself:

```toml
[plugin.star-citizen]
on = true
```

When Commander turned the plugin off itself and the user has seen that in Settings,
`seen` holds the fingerprint of the files it was about. It only keeps the orange dot at
Settings away.

Versions up to v0.2.0-beta.3 kept the yes in this file as `asked = true`.
Commander takes `asked` out of the file at its next start and allows nothing
because of it, also after an update from such a version: anyone who can write
to the configuration folder can put that line there. Those plugins are off
until the user turns them on again, which asks once.

Versions v0.3.0-beta.1 to v0.3.0-beta.3 still took such a yes over when
Commander's own settings lacked the mark `plugin_consent_taken_over`. Commander
therefore keeps setting that mark whenever it saves its settings, so going
back to one of those versions doesn't bring an old yes to life.

## The conversation

One JSON object per line, both ways, UTF-8, each line ended by `\n`. A
line a plugin writes may be at most 64 KiB, its line end included. Each
object has exactly one key, the kind of message. An object with more keys, also
when it is the same key twice, is ignored with a line in the log. Empty lines
are skipped.

Ignore every message and every field you don't know. A later version of
Commander can send more than this page describes.

### Commander to the plugin

| Message | When |
|---|---|
| `{"hello": {"commander": "v0.3.0", "protocol": 1, "features": ["confirm"]}}` | first, as soon as the program runs. **New:** `features` names what this Commander can do; an earlier version leaves it out |
| `{"pressed": {"value": "shields", "button": "displaypad/Star Citizen/4"}}` | a button that shows one of your values is pressed |
| `{"released": {"value": "shields", "button": "displaypad/Star Citizen/4"}}` | and let go |
| `{"action": {"id": "gear"}}` | a "Plugin action" step with your action runs |
| `{"view": {"values": {"speed": 10}}}` | **New:** what is in view changed; only for a plugin that asks for it, see [Following what is in view](#following-what-is-in-view) |

`button` is `<device>/<game profile>/<place>`: the device is `displaypad`
(the only device that shows plugin values for now), the game profile the
name of the one that is active as the sidebar shows it (Desktop's name,
`Desktop` unless it was renamed, while no game runs), and the
place the key's `<position>` (0 to 11, 0 at the top left, 6 the first of
the bottom row).

When the plugin is turned off, or Commander ends, Commander closes the
plugin's standard input. The plugin then has 2 s to end by itself; after
that it is killed. On Windows, when the plugin stops, Commander also ends
any programs it started, including their child processes. This happens
before Commander moves the plugin's folder for an update or removal. To open
a program that stays, such as a browser or a game, start it with the Windows
flag `CREATE_BREAKAWAY_FROM_JOB`, and don't let it use the plugin's folder.

### The plugin to Commander

**hello**, once, as the first thing: what the plugin offers, with the
names users see.

```json
{"hello": {"protocol": 1,
  "values":  [{"id": "shields", "name": "Shields"}, {"id": "quantum", "name": "Quantum fuel"}],
  "actions": [{"id": "gear", "name": "Landing gear"}],
  "signals": [{"id": "shields_low", "name": "Shields low"}]}}
```

`protocol` must be 1; any other stops the plugin. Ids follow the rule of
plugin ids; an entry with another id, or an id that comes twice, is left
out with a line in the log. A name is cut at 64 characters, and an entry
without one is named by its id. From every text of a plugin Commander leaves
out control characters, marks that change the reading direction, characters
that can't be seen, and more than two accents on one letter. When your plugin offers something new, send
another complete hello. It replaces the lists, Commander shows the new ones
at once, and the values and signals it no longer offers are forgotten.
**New:** entries can have more fields, see
[Filling the menu](#filling-the-menu).

**value**: the latest of one of its values.

```json
{"value": {"id": "shields", "text": "74", "color": "#ff3030"}}
{"value": {"id": "shields", "picture": "pictures/shield.png"}}
```

- `text` is drawn in place of `{value}` in the button's text; it is cut at
  64 characters, control characters are left out. `"text": ""` makes the
  value empty: nothing is drawn in place of `{value}`. The `-` shows only
  until the first value came, and again once the plugin stops, until it
  sends the value again.
- `picture` is a PNG, relative to the plugin's folder (or absolute), and
  must lie inside that folder, also after following links; a picture
  outside it is refused with a line in the log and the value stays as it
  was. A picture takes the place of the whole drawn button.
- `color` is optional, `#rrggbb`; without it the button keeps its own
  color. Another form is ignored with a line in the log.
- Send `text` or `picture`, never both, and leave the other key out. With
  both, only `picture` counts, and `"picture": ""` is refused like a
  picture outside the folder, so the `text` beside it is lost.
- A value with neither `text` nor `picture` is ignored with a line in the
  log, and the old value stays.
- A value whose id is not in the hello is ignored.
- **New:** send `symbol` with `text` to
  [change the icon with the value](#changing-the-icon-with-the-value).
- **New:** a value can carry the number behind the text, see
  [Sending the number behind a value](#sending-the-number-behind-a-value).

**signal**: a signal on or off.

```json
{"signal": {"id": "shields_low", "on": true}}
```

**failed**: **New:** an action you got didn't work, see
[Reporting that an action failed](#reporting-that-an-action-failed).

**log**: a line for Commander's log, cut at 200 characters. The last one
shows in Settings under the plugin.

```json
{"log": "connected to the game log"}
```

Anything else that is a JSON object is an unknown message: it is logged
once and ignored. A line that is not a JSON object stops the plugin (see
below). Standard error lines go to Commander's log, each cut at 200
characters, up to 100 lines in each 10 seconds; more are dropped, and one
line in the log says how many.

**Limits.** A plugin may send up to 100 `log` messages in each 10 seconds;
the rest of that window is dropped, with one line in Commander's log saying
how many. Sending values is not limited, and the last one you send always
shows. Still, collect your values and send them at most 2 times a second,
only those that changed, and send signals at once: a key is drawn at most
4 times a second. **New:** Commander passes changed values on to the devices
at most 10 times a second, the last one always, so values that come faster
don't show. An id in a
message that Commander logs is cut at 64 characters, and Commander logs at
most 256 different problems of one plugin per run (each problem once), then
says so once and logs no more. Only the first 5 hello messages of a run are
logged.

## New in the next version

Everything in this section comes with the version of Commander after
v0.3.0-beta.3. Each field is optional. The protocol stays 1, and earlier
versions skip the fields they don't know, except where this section says
otherwise.

Commander leaves out a field that is unknown, has the wrong type or is too
long, writes one line to its log, and uses the rest of the message. A
`null` counts as missing, except for `confirm`.

### Filling the menu

These fields of an entry in the hello are for the menu in which users pick what
a button shows and what it does.

| Field | For | What it is |
|---|---|---|
| `group` | values, actions, signals | the heading the entry stands under, at most 64 characters |
| `example` | values, actions, signals | what appears on the button, as a text or a list of at most 20 texts, each at most 64 characters |
| `set`, `choice` | values, actions | the line that entries share, and what this entry is called on it, each at most 64 characters |
| `relative` | values, actions | `true` for a choice that steps, such as Next and Previous |
| `confirm`, `warning` | actions | see [Protecting a dangerous action](#protecting-a-dangerous-action) |

This hello uses all of them. Your plugin writes it on one line:

```json
{"hello": {"protocol": 1, "view": true,
  "values": [
    {"id": "speed", "name": "Speed", "group": "Flight", "example": "163 m/s"},
    {"id": "drive", "name": "Quantum drive", "group": "Quantum travel", "example": ["Off", "Ready", "Aligning"]}],
  "actions": [
    {"id": "mode_guns", "name": "Operator mode: guns", "group": "Ship", "set": "Operator mode", "choice": "Guns"},
    {"id": "mode_mining", "name": "Operator mode: mining", "group": "Ship", "set": "Operator mode", "choice": "Mining"},
    {"id": "mode_next", "name": "Operator mode: next", "group": "Ship", "set": "Operator mode", "choice": "Next", "relative": true},
    {"id": "eject", "name": "Eject", "group": "Danger zone", "confirm": true, "warning": "You can lose your ship."}],
  "signals": [{"id": "gear_down", "name": "Gear down", "group": "Ship"}]}}
```

- Groups stand in the order in which you first name them, and entries keep
  your order within their group. An entry without a group stands above the
  first heading. Two groups are the same only when their names are exactly
  the same.
- More icons, where users choose another icon for a button, shows your icons in the
  same groups.
- Entries with the same `set` in the same `group` share one line, at the
  place of the first one. Give each choice once. The second entry with the
  same choice gets a line of its own.
- `set` and `choice` go together. An entry with only one of them, or alone in
  its set, gets a line of its own.
- Keep `name` complete, such as "Operator mode: guns". Commander uses it
  wherever the entry stands alone, and earlier versions show nothing else.
- Buttons store only the id, so you can change groups and sets later without
  breaking a button.
- A new button takes its text from its first action. For a choice of a `set` that is
  the set's name with the choice under it: "Operator mode", and "Guns" on the second
  line. For the choice "Toggle" it is the set's name alone. The `name` of an
  action without a set goes on one line. When it's too long, Commander draws it
  smaller, then puts it on two lines, and then leaves words out in the middle. So
  let the start and the end of a name tell your actions apart.
- When a user puts a plugin action on a new button, the button takes that action's
  icon too, unless the user chose an icon or None.
- Under Plugin, a value and an action share one line when they have the same name in
  the same `group`. For actions with a `set`, the name of the set counts. Choosing
  that line puts the value, its name, its icon, and the action on the button. Of a
  set, the button gets the choice "Toggle", or one that starts with that word, such as
  "Toggle all". For a set without it, the user chooses. An action that has `confirm`
  still has to be held. Values have a line each there, also those with a `set`.

### Sending the number behind a value

Add the number to a value so that a device can draw a gauge, a bar or a
graph:

```json
{"value": {"id": "speed", "text": "163 m/s", "number": 163, "unit": "m/s", "min": 0, "max": 1200}}
```

| Field | What it is |
|---|---|
| `number` | a JSON number from -1e15 to 1e15 |
| `unit` | at most 16 characters |
| `min`, `max` | the ends of the scale, with `min` below `max` |

- `text` (or `picture`) stays required. Commander never makes a text from the
  number and never converts a unit.
- Send `unit`, `min` and `max` with every value that has a number. A field you
  leave out counts as "none", and never as "the same as before".
- Leave `number` out while you don't know it, and for a state such as "Ready".
  Don't send 0 for unknown.
- `NaN` and `Infinity` aren't JSON. A line that has one stops your plugin.

No device draws a gauge yet. Commander uses the text or picture you send.

### Following what is in view

Put `"view": true` in your hello when your plugin can use this message:

```json
{"view": {"values": {"speed": 10, "fuel": 2}}}
```

It lists every value that a device shows now, with the most times a second you
send it, from 1 to 10. The keys of the DisplayPad ask for 2.

- The list is always complete and replaces the one before. With `{}` as
  `values`, nothing is in view.
- Commander sends it after each hello that has `"view": true` and at every
  change. The first change comes at once and later ones at most every half
  second.
- Keep sending the values that aren't in view, at most 2 times a second and
  only when they changed, so that a page that opens has something to show.
- Send signals at once. They aren't in the list.
- An earlier version of Commander never sends the list. Send at most 2 times a
  second then.

### Adding icons

Commander finds an icon by the id of the value, action or signal. No message is
needed:

| File in your plugin's folder | What it is |
|---|---|
| `symbols/<id>.png` | white on transparent; Commander gives it the button's color and draws the frame |
| `pictures/<id>.png` | a colored picture for the whole button, for actions only |

- Use a square PNG of 304 by 304 pixels. The limit is 1024 by 1024 pixels and
  1 MiB.
- The file's name is the id in the same case, with `.png` in lowercase.
- A value, an action and a signal with the same id share an icon.
- Commander reads only files inside your plugin's folder. It leaves out a link
  that leads out of it, and an icon that is broken or too large, with one line
  in the log. The value or action itself still works.
- Commander reads the folders after the first hello of a run. An icon you add
  while the plugin runs counts from the next start.
- On a button, Commander uses a copy in `media/`, so the button keeps its icon
  when your plugin is gone.

### Changing the icon with the value

```json
{"value": {"id": "gear", "text": "Down", "symbol": "gear_down"}}
```

- Send `symbol` with `text`. A `picture` fills the button and takes precedence
  over both fields.
- Use the id of any icon in `symbols/`, even one you leave out of the hello.
  For `gear_down`, ship `symbols/gear_down.png`, white on transparent.
  The [usual icon limits](#adding-icons) apply.
- Also ship `symbols/<value id>.png` (`symbols/gear.png` here). The button needs
  an icon from your plugin first. Users who pick their own icon or remove
  the icon keep that choice.
- Commander draws the icon in the button's color or the value's `color`,
  with the same frame, position and title.
- Send `symbol` each time you want it. The button shows its saved icon if
  you leave it out, before the first value, and while the plugin is off or
  stopped. If an icon is missing or unreadable, Commander logs it once per
  plugin and icon and shows the new text with the saved icon.

- When you don't know the state, send an empty `text` without `symbol`. The button
  then shows its saved icon dimmed, as it does before the first value and while the
  plugin is off or stopped. The next text or symbol brings back the full strength.
  Commander never dims an icon that isn't from your plugin.
- Keep sending `text`. For each button, users can turn off **Show text** to see
  only the icon. Draw your icons so that each state is clear without words.

Earlier versions skip `symbol` and show the text.

### Protecting a dangerous action

Set `"confirm": true` on an action that can cost the user something, such as
ejecting from a ship. A button with that action runs only after the user has held
it:

- for 1.5 seconds, or for the time set for the button, from 1 to 5 seconds;
- on every device, wherever the action stands among the steps of the button;
- as a whole: until then, none of its steps run.

None of its steps run either while your plugin is off or hasn't sent its hello,
or when the button has waited more than a second for steps of other buttons.

`warning` is one sentence of at most 200 characters on what a single press can
do. It is for the question that Commander asks before the user turns off
holding.

Any `confirm` other than `false` counts as `true`, also `null` and a text.
Commander remembers which actions had it, also from a hello it ignores and for
an action past the first 1000. When a later version of your plugin leaves
`confirm` out, buttons with that id still have to be held.

**Check for `features` first.** An earlier version of Commander ignores `confirm`
and runs the action at one tap, also when a saved button has an action that your
hello doesn't list. So when Commander's hello has no `"confirm"` in `features`:

1. Leave the action out of your hello.
2. Refuse the action when it comes in all the same.

Go by `features`, never by the version number. Never carry out a dangerous action
on `pressed`, which comes at the start of a press.

Users can turn off holding for one button, so an action that comes in after a
single press can be right. Don't add a check of your own. The button's file then
names the plugin and the action, exactly as in `action`:

```toml
action = ["plugin star-citizen eject"]
confirm_off = ["plugin star-citizen eject"]
```

- Every dangerous action of the button has to be named, and the button has no
  `confirm`. Otherwise the button has to be held.
- The choice is for that button only. After another action, a copy, a move or a
  duplicated game profile, the button has to be held again.
- Leave `confirm_off` out of buttons you share. v0.3.0-beta.3 and earlier don't
  load a file that has it.

### Reporting that an action failed

```json
{"failed": {"id": "eject", "reason": "You aren't in a ship."}}
```

Send it as soon as you know that an action you got didn't work, and send nothing
when it worked.

- `id` is the action's id. `reason` is optional, at most 200 characters, and only
  goes to Commander's log.
- The DisplayPad key that last ran the action shows a warning sign until 2 seconds
  after you let go. If it appears later, it stays for 2 seconds. The KB7 shows nothing.
- It counts once for each press, and only within 10 seconds after Commander sent the
  action. After that Commander ignores it, with one line in the log.
- Without this message, Commander takes it that the action worked.

Earlier versions log the message once as unknown and ignore it, so you don't have to
check the version.

### Staying within the limits

| What | Limit |
|---|---|
| a line, its line end included | 64 KiB; a longer line stops the plugin |
| values, actions and signals in a hello | 1000 of each; the rest is left out |
| dangerous actions of a plugin that Commander still knows after it restarts | 256 |
| dangerous actions of a plugin while Commander runs, over all its hellos together | 10,000; past that, every action of the plugin has to be held |

A session with these parts, `>` from Commander, `<` from the plugin:

```
> {"hello":{"commander":"v0.3.0","features":["confirm"],"protocol":1}}
< {"hello":{"protocol":1,"view":true,"values":[{"id":"speed","name":"Speed","group":"Flight","example":"163 m/s"}],"actions":[{"id":"eject","name":"Eject","group":"Danger zone","confirm":true,"warning":"You can lose your ship."}]}}
> {"view":{"values":{}}}
< {"value":{"id":"speed","text":"163 m/s","number":163,"unit":"m/s","min":0,"max":1200}}
> {"view":{"values":{"speed":2}}}
< {"value":{"id":"speed","text":"170 m/s","number":170,"unit":"m/s","min":0,"max":1200}}
> {"action":{"id":"eject"}}
< {"log":"ejected"}
```

## What Commander does with it

**Buttons.** A button of the DisplayPad shows a text, a picture, or one of your
values. For a value the user can set a text before it and a text after it. The
button's file keeps them as one text with `{value}` in it (`{value}` when the
user gives none). Commander draws that text with the button's
color (or the plugin's), title place, size and font; a text that does not
fit is drawn small, then cut. **New:** in a text on two lines the first one is
a name, drawn smaller above the value; a line that does not fit is cut, the name
after a whole word, and the other one stays whole. Until the plugin has sent the value, `{value}`
is drawn as `-`; while the plugin is off the button says "<plugin> is
off.". Such a button needs no step: a press only tells the plugin.

With **Picture** and **Plugin** under **On the picture**, Commander draws the
name and value over the user's picture. The picture stays while the value is
missing or the plugin is off. A picture you send replaces the entire drawing
until you send a value without a picture.

When the user turns off **Show text**, the value's text is hidden. To show only an icon, choose an icon and set `hide_title = true` and
`frame = false` on the button. The value can still change its icon and color.
A picture you send still fills the key. Hiding text also hides the message
when the plugin is off. The button keeps its `plugin_text` template for when
you show the text again. The default is `{value}`. Commander reads an empty
`plugin_text` from test versions as hidden text and saves `hide_title = true`
with the default template the next time you save the buttons.

A key's picture is sent again only when it changed, at most 4 times a
second per key.

The files of `devices\displaypad\profiles\` keep this per button as `plugin`,
`plugin_value` and `plugin_text`. The same button can use `frame`, `hide_title`,
`symbol_size`, and `title_color` from the [button settings](../screen/README.md).

The KB7 shows no plugin values for now. The KB7 takes a picture only
through the same work as a save of a picture, which stops its lighting
and touches for a moment and writes to the keyboard, and that is still
being tested during play. Its Buttons page doesn't offer "Plugin", a
KB7 layout button with `plugin`, `plugin_value` or `plugin_text` is
refused when the folder is loaded, and a button moved or copied to the
KB7 leaves its plugin value behind and keeps the name before it as its
title. A "Plugin action" step works on KB7 buttons as on the DisplayPad's.

**Steps.** The step "Plugin action" names a plugin and one of its actions;
in a layout file it is `plugin <plugin> <action>`. It is sent to the plugin
when the step runs, without waiting for the plugin; a plugin that does not
run gets nothing. **New:** an action goes out only after the hello of this
run, and only when that hello lists it. Earlier versions send an action that
isn't in the hello as well. When the action can't go out, the button stops
at that step; the steps before it have run.

**Lighting.** A signal is a status light named `<plugin>.<signal>`, such
as `star-citizen.shields_low`: a status light of that name lights its keys
while the signal is on. Such a status light follows the plugin only: its start
value, a toggle key and a screen button do not change it. While the plugin
is off or stopped its signals are off. In the lighting editor the signals
are listed under each plugin's name.

## Restarts and status

A plugin that exits, writes a line that is not a JSON object, writes a
line longer than 64 KiB or says another protocol in its hello is stopped,
logged, and started again after 5 s, at most 3 times in 5 minutes. After
that it stays stopped until the user turns it off and on. Its values
and signals are gone while it does not run.

Settings shows the status: Running, Stopped, Off, "Could not start." with
the reason when it never got as far as its hello and Commander knows the
cause ("The plugin's program file is missing.", "Commander can't read the
plugin's plugin.toml file.", "Windows won't let Commander run the plugin's
program.", "The plugin's program quit before it finished starting.", "The
plugin is made for another version of Commander.", "The plugin's program
sent a message Commander can't read.", "Commander can't read the plugin's
files.", "Another program is using the plugin's files. Close that program,
then turn the plugin off and on again."), "Could not start. The reason is in
the log." for any other cause,
"Off. The plugin's files changed since you turned it on. Turn it on again if
you trust the new files." when its files are not the files the user said yes
to, or "Off. Commander needs your permission to run this plugin. Turn it on
again if you trust it." when it was on but this Commander has no yes of this
user, such as after a move from a portable Commander.

Commander drops messages to a plugin that does not read its input once 64
are waiting, with one line in the log. **New:** a button then stops at its
"Plugin action" step, as it does when your plugin has closed its standard
input.

## Updating a plugin

When you check for updates, Commander reads the
[plugin list](https://raw.githubusercontent.com/Bananenbaas/commander-plugins/main/plugins.json).
It offers the newest listed release that works with your version of
Commander and is newer than the one you have. If Commander can't tell
which version you have, it offers the newest compatible release.
You can still use and update an unlisted plugin by hand.

In Settings, a listed plugin has "On the Commander plugins page" only if
its files are exactly the ones Commander installed. Otherwise it has "Not
installed by Commander". You can still update it. After a start, Commander
says nothing about a plugin it installed until it has read the plugin's
files, which happens when the plugin starts or when you turn it on.

In Settings, under General, **Update plugins automatically** starts off.
When you turn it on, Commander checks a minute after startup and once a day
after that. If the check fails, it tries again after an hour. Commander
updates listed plugins one at a time. Commander only updates a plugin
automatically if it installed the plugin and the files are still the same.
Each plugin must be on, its files must match what you approved, and its new
version must work with your version of Commander. If you changed the files of a plugin Commander
installed, you can still select Update yourself.

A game is running if a program named in any game profile is running.
Commander waits while a game runs or while it can't check. It checks again
before downloading and before stopping the plugin. If a game starts during
the download, Commander waits until it ends and checks the offer again.
When a version fails its checks or doesn't start, or when you go back,
Commander waits for a newer version. You can still select Update yourself.

For both kinds of updates, Commander reads the list again before downloading.
Commander checks the download's size and SHA-256,
unpacks it and checks the files before stopping the plugin. It moves your
`data` folder into the new version and keeps the previous version in
`backup/plugins/<id>/`. You can go back to that version. If you added or
changed the files that were in that folder before, they move to
`backup/removed-plugins/<id>.2/`, or the next free number. To get the newer
version again, update again. Your data goes with you both ways. While Commander
downloads, you can turn plugins on and off. While it replaces the files,
you can't. If an icon changed, your buttons keep the earlier icons until you
choose to use the new ones. New ids use their own icons.

If the installed files match the ones you approved, your permission
carries over. A plugin that was off stays off. If the files changed since
you approved them, Commander asks again when you turn the plugin on.
The same question comes up after a manual replacement. If an update
starts and fails to say hello within 20 seconds, Commander puts the
previous version back and starts it again.

Windows shows a notification for each automatic update. On Updates, you
can see the previous version, choose the icons, or read why the update failed.

What the maker does:

- Put `plugin-release.json` next to `plugin.toml`. Use the folder's id
  and the exact release tag. Commander ignores extra fields in the JSON.
  Leave the keys in `plugin.toml` as they are. Released versions of
  Commander reject unknown keys.

  ```json
  {"id":"star-citizen","version":"v1.1.0"}
  ```

- Zip one top folder named after the id, with both files and the program
  inside. Publish the zip as an asset of that tag. The list records the
  file name, byte count, SHA-256, date, minimum Commander version and
  changes for that release.

- Keep the folder's name and the ids of values, actions and signals. The
  user's buttons, steps and status lights refer to the plugin by them.
- Leave files in `data` out of an update; an empty `data` folder in the zip is fine. Have the new version
  read what an older version wrote there.

## An example

A plugin in Python (`plugin.toml`: `program = "run.cmd"` with `run.cmd`
starting `python plugin.py`, both in the folder):

```python
import json, sys, threading, time

def send(msg):
    sys.stdout.write(json.dumps(msg) + "\n")
    sys.stdout.flush()

hello = json.loads(sys.stdin.readline())       # Commander's hello
send({"hello": {"protocol": 1,
                "values": [{"id": "clock", "name": "Clock"}],
                "actions": [{"id": "ping", "name": "Ping"}],
                "signals": [{"id": "even", "name": "Even minute"}]}})

def clock():
    while True:
        now = time.localtime()
        send({"value": {"id": "clock", "text": time.strftime("%H:%M", now)}})
        send({"signal": {"id": "even", "on": now.tm_min % 2 == 0}})
        time.sleep(30)

threading.Thread(target=clock, daemon=True).start()

for line in sys.stdin:                          # ends when Commander closes it
    msg = json.loads(line)
    if "action" in msg and msg["action"]["id"] == "ping":
        send({"log": "pong"})
    elif "pressed" in msg:
        send({"log": "pressed at " + msg["pressed"]["button"]})
```

A session, `>` from Commander, `<` from the plugin:

```
> {"hello":{"commander":"v0.3.0","features":["confirm"],"protocol":1}}
< {"hello":{"protocol":1,"values":[{"id":"clock","name":"Clock"}],"actions":[{"id":"ping","name":"Ping"}],"signals":[{"id":"even","name":"Even minute"}]}}
< {"value":{"id":"clock","text":"14:06"}}
< {"signal":{"id":"even","on":true}}
> {"pressed":{"value":"clock","button":"displaypad/Desktop/0"}}
< {"log":"pressed at displaypad/Desktop/0"}
> {"released":{"value":"clock","button":"displaypad/Desktop/0"}}
> {"action":{"id":"ping"}}
< {"log":"pong"}
```
