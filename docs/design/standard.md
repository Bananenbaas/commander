# Standard: the keyboard as it was, and Commander back on

Status: built 2026-11-29, not yet tested on a keyboard. Written 2026-11-29.
What was decided while building is under "As built"; the checklist on the
keyboard, with its results still open, is under "Testing".

## Intent

A player must be able to trust Commander with the keyboard. That needs two
things Commander does not have today:

1. **A way back.** Whatever Commander wrote to the keyboard can be undone
   from Commander itself, without Swarm II: the keyboard gets the buttons,
   names and stored lighting it had before Commander first touched it.
2. **A way forward again.** When something else changed the keyboard (a
   reset in Swarm II, another program, a firmware update), Commander notices
   and can put its own layout back completely, pictures included.

Why now: on 2026-11-29 the owner reset the keyboard in Swarm II. Commander
kept showing its own layout in the window, offered nothing to save, and a
normal save would have left the buttons without pictures, because it trusts
its record of what the keyboard holds.

## Goals

- "Standard" exists per keyboard: a snapshot taken before Commander's first
  write, kept in the configuration folder.
- **Back to standard** writes that snapshot to the keyboard and puts
  Commander to rest for that keyboard. Rest survives a restart of Commander
  and of the computer.
- **Commander back on** ends the rest and puts the whole layout back.
- Commander notices at every start that the keyboard no longer holds what it
  wrote, says so, and lets the player choose. It never overwrites silently.
- Only commands Commander already uses are sent.

## Non-goals for now

- Pictures and backgrounds are not part of the standard: the keyboard gives
  no way to read them back. A picture that Swarm II had put on a button that
  Commander later took over cannot return.
- Pages 2 and 3 of the standard beyond what the tables below hold.
- The installer and an uninstall step that goes back to standard: later, in
  the installer's own design.
- The Mountain devices: the same idea applies, their own design.

## Anti-goals

- Commander never sends the keyboard's own reset command (report `0xa5`,
  seen in capture 53 as the whole of Swarm II's "reset to default"). The
  standard is written back table by table.
- No write without the player asking for it: noticing a difference leads to a
  question, not to an apply.
- No claim that the standard is "factory" unless the tables read equal the
  factory tables Commander knows.

## Constraints

- Measured 2026-11-29, read only, on the owner's keyboard after Swarm II's
  full reset (files in the owner's `factory-2026-11-29` folder): the names are
  `DEFAULT 01` to `DEFAULT 05`; every profile has positions 0 to 2 empty in
  `0x29` (the three built-in widgets live in `0x25`) and positions 3 to 11 as
  the keys PRINT, SCR LK, BREAK, INS, HOME, PGUP, DEL, END, PGDOWN; stored
  lighting at brightness 100. The tables of the five profiles differ only in
  what follows from the profile number. Whether other units or firmware
  versions have the same factory tables is unknown.
- Capture 53: Swarm II's "reset page" writes a profile's `0x29` and its
  widget types (`0x25` whole, or `0x35` for one position). Its full reset is
  one `0xa5` write; the keyboard restores names and stored lighting itself.
- Reading a table of an inactive profile works without switching (measured
  2026-11-24). Writing needs the profile active, as apply does today.
- The window never writes to a device; it asks Commander (the narrow set of
  calls in `commander-gui.md`).

## Approaches considered

1. **Snapshot of the tables, written back by Commander** (chosen). Uses the
   reads and writes Commander has. Works without Swarm II. Cannot bring back
   pictures.
2. **Send the keyboard's reset command.** One write and the keyboard does the
   rest, pictures aside. Ruled out: it is a factory reset command, it erases
   more than Commander wrote, and what else it clears is unknown.
3. **Only the per-position originals the ledger keeps today.** Already there,
   but it covers positions, not names or stored lighting, and is lost with the
   ledger.

## Design

### The snapshot

- Stored in `standard/` in the configuration folder: `names.bin` (`0x16`),
  and per profile `p<N>-buttons.bin` (`0x29`), `p<N>-types.bin` (`0x25`),
  `p<N>-lights.bin` (`0x11`), each exactly as read, plus `standard.toml` with
  the date, the Commander version, and `kind`.
- `kind` is `factory` when every table equals the factory tables built into
  Commander (compared with the profile number set), else `found`.
- **When it is taken**: before the first write of an apply or a save, when
  `standard/` does not exist and the ledger holds no position (Commander
  never wrote to this keyboard from this folder). A snapshot that fails to
  read in full stops that apply with the reason; nothing is written.
- **Folders that already manage a keyboard** (every user of beta.8 and
  before) have no snapshot and a keyboard Commander already changed. For them
  the standard is the built-in factory tables, `kind = "builtin"`, and the
  window says so: "Commander did not see this keyboard before it changed it.
  Standard is the factory layout."
- A snapshot is never replaced by Commander. The Standard page has "Take the
  standard again from the keyboard as it is now", behind a confirmation.

### Back to standard

- Asked in the window, confirmed in a dialog that names what happens.
- Commander pauses the run (as for an apply), then for the names table and
  for each of the five profiles: switch to it, write `0x29`, wait 200 ms,
  write `0x25`, wait for the redraw, write `0x11`. The order and waits are
  apply's. It ends on profile 1.
- On success the ledger drops every owner and original (the positions are no
  longer Commander's); the picture hashes stay, so a later "back on" need not
  send pictures the keyboard still holds.
- Commander then goes to **rest** for this keyboard.
- A failure part-way is reported with the profile it stopped at. The player
  can run it again; it is written whole each time.

### Rest

- `standard/rest` exists while at rest; that is the whole state.
- At rest Commander opens the keyboard for nothing: no profile switching, no
  lighting, no mixer page, no touch handling. The keyboard behaves as without
  Commander.
- Tray and title bar say "KB7 at rest · standard layout". The window still
  edits and saves the layout files; a save says "Saved. It goes on the
  keyboard when Commander is turned back on."
- Rest ends only by "Commander back on".

### Commander back on

- Removes `standard/rest`, then applies the whole configuration: names,
  tables, stored lighting, pictures. Pictures are all sent again when
  Commander has reason to doubt its record (see below); otherwise only those
  whose slot does not hold them.
- Then the run starts as after any apply.

### Noticing that the keyboard changed

- At the first connect after Commander starts, and after Swarm II closes (as
  today), Commander reads the names table and the `0x29` of every managed
  profile and compares them with what apply would leave. Today this check
  runs only after Swarm II and ends in a log line.
- When they differ and Commander is not at rest, the run goes on (actions
  still work for positions that match) and the window and tray show:
  "The KB7 no longer holds Commander's layout. It was changed by other
  software or reset." with two choices:
  - **Put my layout back**: apply with every picture sent again, because the
    record of the slots cannot be trusted after an outside change.
  - **Leave the keyboard as it is**: go to rest. When there is no snapshot
    yet, the tables as they are now become the standard.
- The notice stays until one is chosen. Nothing is written before that.

### Where it lives in the window

A new tab **Standard** on the KB7 page, after Profile:

```
STANDARD
The keyboard as it was before Commander.
Taken 29 Nov 2026 · factory layout

[ Back to standard ]     Commander stops using the KB7 until you turn it back on.

When Commander is at rest:
[ Commander back on ]    Puts your buttons, names, lighting and pictures back.

Pictures and backgrounds are not part of the standard.
Take the standard again from the keyboard as it is now
```

The notice about a changed keyboard is a bar at the top of the KB7 page, on
every tab, with its two buttons.

### Calls

Added to the narrow set: `standard(device)` (date, kind, at rest, changed),
`toStandard(device)`, `backOn(device)`, `retakeStandard(device)`,
`keepAsIs(device)`. `state()` carries `rest` and `changed` per device.

### Command line

`kb7screen standard <config>` writes the standard back and sets rest;
`kb7screen apply <config> --full` already is "back on" and also removes
`standard/rest`. `kb7screen restore` stays as it is.

## Testing

- Unit: taking the snapshot (complete or not at all), `kind` detection,
  the write order of "back to standard" against the fake keyboard, ledger
  after it, rest honoured by the run, the comparison at first connect.
- On the keyboard, by the owner, from the factory state it is in now, with
  Swarm II closed: the checklist below.

### Checklist on the keyboard

Not run yet. No result below is measured; each is filled in when its step
has been done on the keyboard.

1. First start with a fresh folder: an apply takes a `factory` snapshot;
   `standard/standard.toml` says `kind = "factory"`; the sixteen files equal
   the ones in `factory-2026-11-29`.
   Result: open.
2. Apply the layout; Back to standard in the window; `kb7screen read
   --profile N` and a new read of all tables compare byte for byte with the
   snapshot; the tray says "KB7 at rest · standard layout".
   Result: open.
3. Restart the computer: Commander stays at rest and opens nothing (no
   lighting, no profile switch).
   Result: open.
4. Save a change in the window at rest: "Saved. It goes on the keyboard when
   Commander is turned back on."
   Result: open.
5. Commander back on: buttons, names, lighting and every picture are back;
   the run starts.
   Result: open.
6. Reset in Swarm II, close it: the notice shows in the window and as a
   balloon; nothing is written until a choice; Put my layout back sends
   every picture; a second reset and Leave the keyboard as it is goes to
   rest.
   Result: open.
7. `kb7screen standard <config>` and `kb7screen apply <config> --full` with
   Commander quit.
   Result: open.
8. Light and dark, keyboard only, with a screen reader on the notice.
   Result: open.

## As built

Built 2026-11-29 and covered by unit tests; nothing here is measured on a
keyboard yet. Where the design above left something open or reads
otherwise, this is what was built.

The snapshot:

- Files and code use the keyboard's profile numbers 0 to 4 (`p0-buttons.bin`
  to `p4-lights.bin`). "It ends on profile 1" is the first profile, number 0.
- A snapshot exists when `standard/standard.toml` exists and loads;
  `standard/` alone (it can hold only the two markers) is not one.
- A standard is taken only from a keyboard Commander never wrote to: there
  is no snapshot and the ledger is untouched (no position, no slot with a
  known picture, no original). "The ledger holds no position" is not
  enough: after `kb7screen restore` on every profile, or once every button
  was removed, the names and stored lighting Commander wrote are still on
  the keyboard. Such a folder gets the built-in factory standard.
- `kind`: all sixteen factory files are embedded, and `0x29`, `0x25` and
  `0x11` are compared byte for byte per profile, not "with the profile
  number set": the measured `0x11` tables differ per profile in bytes 4 and
  7 as well. Whether profile 0's values there are factory or a trace of
  profile 0 being active when it was read is not measured; another keyboard
  may read `found` although it is factory, which only changes a label.
- The names table is compared by its five names, because the bytes after a
  name's NUL are leftovers. The snapshot stores and writes back the bytes
  as read.
- The built-in standard zero-fills each name field after its name, and is
  saved to `standard/` with `kind = "builtin"` when it is first written
  back, so it stays the standard once the ledger is empty.
- A lost ledger looks like a keyboard never touched: with no snapshot, the
  next apply takes Commander's own layout as the standard (`found`).
  Accepted; "Take the standard again" is the way out.
- "Take the standard again" is allowed while Commander's layout is on the
  keyboard. The question then adds "The KB7 holds Commander's layout now.",
  only when a standard exists. The replaced snapshot is kept in
  `standard/replaced-<date>/`. When the new snapshot cannot be written, the
  old files are moved back and the old standard stays.
- `internal/standard` writes `standard/` itself, as the ledger and the
  request file have their own writers; the "One writer" invariant in
  `docs/DEVELOPMENT.md` says so.

The two markers in `standard/`:

- `standard/rest` holds one word, how the rest began: `standard` (the
  standard was written back) or `asis` (the keyboard was left as it is). An
  empty marker, as written before the word was recorded, reads as
  `standard`. Tray and title bar say "KB7 at rest · standard layout" or
  "KB7 at rest · left as it is".
- `standard/changed` holds one word, why the notice is up: `found` (the
  comparison found the keyboard changed) or `unfinished` (work of
  Commander's on the keyboard did not finish: a failed or stopped back to
  standard, a failed back on). Every change of the notice is written to it
  and it is read at start, so the notice is up again after a restart
  without a new comparison, also when the ledger holds no position. A
  marker with another word, or one that cannot be read, counts as `found`.
- A rest marker that is there and cannot be read counts as a rest: no run
  is started, the phase is `resting`, and the error says "the rest marker
  could not be read: ...; Commander leaves the KB7 alone". The command line
  refuses every apply then, `--full` included.
- Only `internal/standard` writes the two markers.

Back to standard, rest and back on:

- The names table is written first, then the five profiles.
- Back to standard before Commander ever wrote (no snapshot, untouched
  ledger) takes the snapshot, writes nothing and goes to rest.
- A back to standard that fails: no rest, the run starts again, and the
  notice of a changed keyboard is raised, with the reason `unfinished`. The
  ledger releases each profile as it is written, so it stays true after a
  failure. When it failed before any table was sent (Swarm II runs, the
  keyboard was not found), the keyboard is as it was and no notice is
  raised. A failed Commander back on raises it in every case: the rest has
  ended and the keyboard does not hold the layout.
- Rest is honoured by the supervisor: at rest it starts no run (phase
  `resting`), so nothing opens the keyboard; `kb7screen run` behaves the
  same.
- Commander back on removes `standard/rest` first and then applies. When
  that apply is refused or fails, Commander is on and the notice offers
  "Put my layout back"; the failure is kept in `standard/changed`
  (`unfinished`), so the notice is up after a restart too. A configuration
  that does not load is refused before the rest is ended.
- The command line has the other order: `kb7screen apply --full` at rest
  applies first and removes `standard/rest` only when the apply worked. A
  failure leaves the folder at rest and its error ends with "the KB7 stays
  at rest". No process is there to show a notice, so the rest is the safe
  state to fall back on.
- `kb7screen standard` that fails or is stopped after its first table was
  sent has no rest to fall back on: it sets `standard/changed` to
  `unfinished`. A `kb7screen standard` or `kb7screen apply` that worked
  removes that marker.
- `kb7screen apply` without `--full` is refused at rest and names `--full`;
  the refusal says "at rest with its standard layout" or "at rest, left as
  it is".
- An Apply asked at rest from the tray ends in the note "Commander is at
  rest: nothing goes on the KB7 until Commander is turned back on." The
  window keeps its own line after a save.

The notice:

- The comparison at the first connect is asked of every new run until one
  has reported, so a reload before the keyboard was connected does not lose
  it. Names are compared only for profiles whose layout has a name. It is
  skipped for a keyboard Commander never wrote to (the ledger holds no
  position). A comparison in which a table could not be read and no
  difference was seen is made again at the next connect.
- The bar's second sentence follows the reason: "It was changed by other
  software or reset." for `found`, "Commander's last change to it did not
  finish." for `unfinished`. The balloon uses the same sentence.
- "Put my layout back" is the `backOn` call: not at rest it is an apply with
  every picture sent again.
- A request is looked at when Commander comes to carry it out, not when it
  was asked. "Leave the keyboard as it is" is carried out only while the
  notice is up and Commander is not at rest; "Put my layout back" while
  Commander is on only while the notice is up. Otherwise the request is
  dropped with a line in the log. `kb7screen apply --full` stays the way to
  send every picture without a notice.
- The window sends no request twice: after Commander took one, the buttons
  stay busy until the state shows it (work on the keyboard, the rest, a
  change of the notice, an error), for at most 15 seconds.
- Any apply while the notice is up sends every picture again and ends the
  notice when it worked; a save is the player asking. Whether every picture
  is sent, and whether a back to standard doubts the picture slots, is
  decided after the run has stopped, so a comparison reported during the
  stop counts.
- After "Leave the keyboard as it is" the ledger is emptied whole on
  purpose (every position released, every picture forgotten), so it is
  untouched again, with a snapshot present by then.
- The tray shows a balloon ("KB7 changed") and sends the player to the
  window for the choice; its menu gains "Commander back on" while at rest.
  The balloon is left out at rest.
- After a choice that failed, the bar shows the error under its buttons;
  an error that was there before the choice is left out.

The window, the tray and the calls:

- The `device` argument of the five calls is optional and, when given, must
  be `kb7`.
- `state()` also carries `changedBy` for the device (`found`, `unfinished`
  or empty) and `errorFrom`, which is `standard` when the error is that of
  work for the standard, and stays so for as long as the states that follow
  carry the same error text. The Standard tab shows the state's error as the
  failure of its request only then, or, for "Commander back on", which is
  an apply, when it is not.
- The line after a save at rest is a line of its own above the save bar.
  The Buttons, Lighting and Profile tabs then leave out their own line
  about putting something on the KB7.
- The tray shows no "Applying buttons and lighting" balloon for work on the
  standard, and the outcome of that work has the title "Commander", also
  while the run goes on.
- Texts the design did not give: the questions' buttons ("Back to standard"
  and "Keep Commander on"; "Take the standard again" and "Keep the
  standard"), and the leads of the error lines ("Could not go back to
  standard", "Could not turn Commander back on", "Could not take the
  standard again", "Could not read the standard", "Could not put the layout
  back", "Could not leave the keyboard as it is").

## Left to the builder

- The exact wording of dialogs, in the tone of the existing window.
- Whether the factory tables are embedded as bytes or built from the
  measured pattern.
- How the bar and the tab look, within the existing look.
