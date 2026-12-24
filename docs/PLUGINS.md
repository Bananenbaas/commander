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
```

The folder's name is the plugin's id: 1 to 64 letters `a` to `z`, `A` to
`Z`, digits, `-` and `_`. A folder with another name is not a plugin.

`plugin.toml`:

```toml
name = "Star Citizen"       # the name users see; the id when left out
program = "sc-plugin.exe"   # relative to this folder, and inside it
args = ["--quiet"]          # optional
```

Unknown keys are an error. The program must lie inside the plugin's folder,
also after following links. Commander starts it:

- without a window (on Windows with `CREATE_NO_WINDOW`), with the plugin's
  folder as working directory;
- only while the user has switched the plugin on in Settings. Every
  plugin is off until then, and the first time Commander asks: "Switch on
  the plugin "<name>"? It is a program that runs on this PC with your
  rights, started by Commander. Only switch on plugins you trust." The
  answer is kept with Commander's own settings, not in the configuration
  folder, together with a fingerprint of every file in the plugin's
  folder, and on Windows sealed for the Windows user who gave it. A yes
  in a configuration folder copied from someone else therefore counts for
  nothing (see below for the one exception when upgrading);
- only while its files are the files the user said yes to. Before every
  start Commander fingerprints the plugin's folder again; when any file
  was added, changed or removed since, the plugin is not started and is
  off until the user switches it on again, which asks again. Until then
  its status in Settings reads "Off. The plugin's files changed since you
  switched it on. Switch it on again if you trust the new files." This
  stays after Commander restarts, as the yes is kept and the check before
  the start refuses the files again; switching the plugin off makes it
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
plugins are switched on; it allows nothing by itself:

```toml
[plugin.star-citizen]
on = true
```

Older versions of Commander kept the yes in this file as `asked = true`.
When Commander is updated from such a version, it takes each such yes
over once at its first start, with the files the plugin has at that
moment, and takes `asked` out of the file. It knows it was updated when
its own settings file exists but lacks the mark
`plugin_consent_taken_over`, which every settings file of a newer version
carries. A new installation, or one whose own settings file is gone,
takes nothing over: those plugins ask. After that, `asked` in this file
counts for nothing.

What this cannot tell apart:

- Taking `plugin_consent_taken_over` out of Commander's own settings by
  hand, or a save by an older version of Commander, which drops it, makes
  the next start take over again.
- A portable Commander keeps its own settings inside its folder. Such a
  folder made by an older version and copied whole from someone else
  brings that person's yes along once.
- An older version that never wrote its own settings file leaves nothing
  to show the update, so its plugins ask once.

## The conversation

One JSON object per line, both ways, UTF-8, each line ended by `\n`. A
line a plugin writes may be at most 64 KiB, its line end included. Each
object has exactly one key, the kind of message. Empty lines are skipped.

### Commander to the plugin

| Message | When |
|---|---|
| `{"hello": {"commander": "v0.2.0", "protocol": 1}}` | first, as soon as the program runs |
| `{"pressed": {"value": "shields", "button": "displaypad/Star Citizen/4"}}` | a button that shows one of your values is pressed |
| `{"released": {"value": "shields", "button": "displaypad/Star Citizen/4"}}` | and let go |
| `{"action": {"id": "gear"}}` | a "Plugin action" step with your action runs |

`button` is `<device>/<game profile>/<place>`: the device is `displaypad`
(the only device that shows plugin values for now), the game profile the
name of the one that is active as the sidebar shows it (Desktop's name,
`Desktop` unless it was renamed, while no game runs), and the
place the key's `<position>` (0 to 11, 0 at the top left, 6 the first of
the bottom row).

When the plugin is switched off, or Commander ends, Commander closes the
plugin's standard input. The plugin then has 2 s to end by itself; after
that it is killed.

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
without one is named by its id. A later hello replaces the lists, and the
values and signals it no longer offers are forgotten.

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

**signal**: a signal on or off.

```json
{"signal": {"id": "shields_low", "on": true}}
```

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
4 times a second, and every change costs Commander work. An id in a
message that Commander logs is cut at 64 characters, and Commander logs at
most 256 different problems of one plugin per run (each problem once), then
says so once and logs no more. Only the first 5 hello messages of a run are
logged.

## What Commander does with it

**Buttons.** In the DisplayPad's button editor a button "Shows" its Title
or a Plugin value: the plugin, the value and a text with `{value}` in it (`{value}`
when the user gives none). Commander draws that text with the button's
color (or the plugin's), title place, size and font; a text that does not
fit is drawn small, then cut. Until the plugin has sent the value, `{value}`
is drawn as `-`; while the plugin is off the button says "<plugin> is
off.". Such a button needs no step: a press only tells the plugin.

A key's picture is sent again only when it changed, at most 4 times a
second per key (a key's picture takes about 15 ms).

The files of `devices\displaypad\profiles\` keep this per button as `plugin`,
`plugin_value` and `plugin_text`.

The KB7 shows no plugin values for now. The KB7 takes a picture only
through the same work as a save of a picture, which stops its lighting
and touches for a moment and writes to the keyboard, and that is still
being tested during play. Its button editor does not offer "Shows", a
KB7 layout button with `plugin`, `plugin_value` or `plugin_text` is
refused when the folder is loaded, and a button moved or copied to the
KB7 leaves its plugin value behind. A "Plugin action" step works on KB7
buttons as on the DisplayPad's.

**Steps.** The step "Plugin action" names a plugin and one of its actions;
in a layout file it is `plugin <plugin> <action>`. It is sent to the plugin
when the step runs, without waiting for the plugin; a plugin that does not
run gets nothing.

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
that it stays stopped until the user switches it off and on. Its values
and signals are gone while it does not run.

Settings shows the status: Running, Stopped, Off, "Could not start." with
the reason when it never got as far as its hello and Commander knows the
cause ("The plugin's program file is missing.", "Commander can't read the
plugin's plugin.toml file.", "Windows won't let Commander run the plugin's
program.", "The plugin's program quit before it finished starting.", "The
plugin is made for another version of Commander.", "The plugin's program
sent a message Commander can't read."), "Could not start. The reason is in
the log." for any other cause, or "Off. The plugin's files changed
since you switched it on. Switch it on again if you trust the new files."
when its files are not the files the user said yes to.

Commander drops messages to a plugin that does not read its input once 64
are waiting, with one line in the log.

## Updating a plugin

What the user does:

1. Switch the plugin off in Settings, so its program ends.
2. Replace the files in the plugin's folder, but leave its `data` folder
   alone: that is where the plugin keeps its own files.
3. Switch the plugin on. Its files are no longer the files the user said
   yes to, so Commander asks at once: "Switch on the plugin "<name>"? The
   plugin's files changed since you switched it on. It is a program that
   runs on this PC with your rights, started by Commander. Only switch on
   plugins you trust."

The plugin starts only after the yes. That yes is for the files that were
there when the question came: when they are replaced before the answer,
Commander asks again.

What the maker does:

- Keep the folder's name and the ids of values, actions and signals. The
  user's buttons, steps and status lights refer to the plugin by them.
- Leave `data` out of the files of an update, and have the new version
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
> {"hello":{"commander":"v0.2.0","protocol":1}}
< {"hello":{"protocol":1,"values":[{"id":"clock","name":"Clock"}],"actions":[{"id":"ping","name":"Ping"}],"signals":[{"id":"even","name":"Even minute"}]}}
< {"value":{"id":"clock","text":"14:06"}}
< {"signal":{"id":"even","on":true}}
> {"pressed":{"value":"clock","button":"displaypad/Desktop/0"}}
< {"log":"pressed at displaypad/Desktop/0"}
> {"released":{"value":"clock","button":"displaypad/Desktop/0"}}
> {"action":{"id":"ping"}}
< {"log":"pong"}
```
