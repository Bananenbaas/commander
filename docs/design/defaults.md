# Keyboard defaults: the keyboard as it was, and the Commander profiles put back

Status: built 2026-11-29 and tried the same evening on our keyboard, from the window only;
see "Tried on the keyboard, 2026-11-29 evening" under Testing. Written 2026-11-29.
What was decided while building is under "As built"; the checklist on the
keyboard, with what was measured so far, is under "Testing".

The feature was first built under the name "standard" and renamed on
2026-11-29. Every text a user reads says what is on the keyboard: the
keyboard defaults, or the user's Commander profiles. The code keeps one
word of its own, "rest", for the state in which Commander does not use the
keyboard; a user never reads it.

## Intent

A user must be able to trust Commander with the keyboard. That needs two
things Commander did not have:

1. **A way back.** Whatever Commander wrote to the keyboard can be undone
   from Commander itself, without Swarm II: the keyboard gets the buttons,
   names and stored lighting it had before Commander first touched it.
2. **A way forward again.** When something else changed the keyboard (a
   reset in Swarm II, another program, a firmware update), Commander notices
   and can put its own layout on it again completely, pictures included.

Why now: on 2026-11-29 the keyboard was reset in Swarm II. Commander
kept showing its own layout in the window, offered nothing to save, and a
normal save would have left the buttons without pictures, because it trusts
its record of what the keyboard holds.

## Goals

- The keyboard defaults exist per keyboard: a snapshot saved before
  Commander's first write, kept in the configuration folder.
- **Restore keyboard defaults** writes that snapshot to the keyboard, after
  which Commander does not use that keyboard. That survives a restart of
  Commander and of the computer.
- **Put Commander profiles back** makes Commander use the keyboard again and
  puts the whole layout on it.
- Commander notices at every start that the keyboard no longer holds what it
  wrote, says so, and lets the user choose. It never overwrites silently.
- Only commands Commander already uses are sent. (The factory reset, added
  on the same day as a feature of its own, is the one command beyond those;
  see "Factory reset".)

## Non-goals for now

- Pictures and backgrounds are not part of the defaults: the keyboard gives
  no way to read them back. A picture that Swarm II had put on a button that
  Commander later took over cannot return.
- Pages 2 and 3 of the defaults beyond what the tables below hold.
- The installer and an uninstall step that restores the defaults: later, in
  the installer's own design.
- The Mountain devices: the same idea applies, their own design.

## Anti-goals

- The keyboard's own reset command (report `0xa5`, the whole of Swarm II's
  "reset to default" in captures 53 and 57) is never sent by Commander on
  its own, and never as a step of other work. "Restore keyboard defaults"
  writes the defaults table by table. Until 2026-11-29 the rule was that the
  reset is never sent at all. That changed the same day: a factory reset
  may be sent on the user's explicit request, because someone without
  Swarm II who wants to sell the keyboard has no other way, and because
  "Restore keyboard defaults" writes back only the tables Commander knows
  (buttons, names, stored lighting) while pictures and backgrounds stay.
  Firmware update, bootloader and Swarm II's "recover" function stay
  forbidden.
- No write without the user asking for it: noticing a difference leads to a
  question, not to an apply.
- No claim that the defaults are "factory" unless the tables read equal the
  factory tables Commander knows.

## Constraints

- Measured 2026-11-29, read only, on our keyboard after Swarm II's
  full reset (files in a local `factory-2026-11-29` folder): the names are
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

1. **Snapshot of the tables, written by Commander** (chosen). Uses the reads
   and writes Commander has. Works without Swarm II. Cannot bring back
   pictures.
2. **Send the keyboard's reset command.** One write and the keyboard does
   everything else, pictures aside. Ruled out: it is a factory reset
   command, it erases more than Commander wrote, and what else it clears is
   unknown. That still holds for restoring the defaults; since 2026-11-29
   the reset exists as a feature of its own that the user asks for (see
   "Factory reset").
3. **Only the per-position originals the ledger keeps today.** Already there,
   but it covers positions, not names or stored lighting, and is lost with the
   ledger.

## Design

### The snapshot

- Stored in `defaults/` in the configuration folder: `names.bin` (`0x16`),
  and per profile `p<N>-buttons.bin` (`0x29`), `p<N>-types.bin` (`0x25`),
  `p<N>-lights.bin` (`0x11`), each exactly as read, plus `defaults.toml` with
  the date, the Commander version, and `kind`.
- `kind` is `factory` when every table equals the factory tables built into
  Commander (compared with the profile number set), else `found`.
- **When it is saved**: before the first write of an apply or a save, when
  `defaults/` does not exist and the ledger holds no position (Commander
  never wrote to this keyboard from this folder). A snapshot that fails to
  read in full stops that apply with the reason; nothing is written.
- **Folders that already manage a keyboard** (every user of beta.8 and
  before) have no snapshot and a keyboard Commander already changed. For them
  the defaults are the built-in factory tables, `kind = "builtin"`, and the
  window says so: "Commander did not see this keyboard before it changed it.
  The defaults are the factory layout."
- A snapshot is never replaced by Commander. The Defaults tab has "Save the
  keyboard as it is now as the defaults", behind a confirmation.

### Restore keyboard defaults

- Asked in the window, confirmed in a dialog that names what happens.
- Commander stops the run (as for an apply), then for the names table and
  for each of the five profiles: switch to it, write `0x29`, wait 200 ms,
  write `0x25`, wait for the redraw, write `0x11`. The order and waits are
  apply's. It ends on profile 1.
- On success the ledger drops every owner and original (the positions are no
  longer Commander's); the picture hashes stay, so putting the profiles back
  later need not send pictures the keyboard still holds.
- Commander then stops using this keyboard.
- A failure part-way is reported with the profile it stopped at. The user
  can run it again; it is written whole each time.

### While Commander is not using the KB7

- `defaults/rest` exists while Commander does not use the keyboard; that is
  the whole state. "Rest" is the code's word for it.
- Commander then opens the keyboard for nothing: no profile switching, no
  lighting, no mixer page, no touch handling. The keyboard behaves as without
  Commander.
- Tray and title bar say "KB7 on keyboard defaults". The window still edits
  and saves the layout files; a save says "Saved. It goes on the KB7 when you
  put your Commander profiles back."
- It ends only by "Put Commander profiles back".

### Put Commander profiles back

- Removes `defaults/rest`, then applies the whole configuration: names,
  tables, stored lighting, pictures. Pictures are all sent again when
  Commander has reason to doubt its record (see below); otherwise only those
  whose slot does not hold them.
- Then the run starts as after any apply.

### Noticing that the keyboard changed

- At the first connect after Commander starts, and after Swarm II closes (as
  today), Commander reads the names table and the `0x29` of every managed
  profile and compares them with what apply would leave. Before this feature
  the check ran only after Swarm II and ended in a log line.
- When they differ and Commander uses the keyboard, the run goes on (actions
  still work for positions that match) and the window and tray show:
  "The KB7 no longer has your Commander profiles. Other software changed it,
  or it was reset." with two choices:
  - **Put Commander profiles back**: apply with every picture sent again,
    because the record of the slots cannot be trusted after an outside
    change.
  - **Keep the keyboard as it is**: Commander stops using the keyboard. When
    there is no snapshot yet, the tables as they are now become the defaults.
- The notice stays until one is chosen. Nothing is written before that.

### Factory reset

Added 2026-11-29, after the rule about the keyboard's own reset changed (see
"Anti-goals"). It is not part of restoring the defaults and is never used
for it: it is a section of its own under everything else on the Defaults
tab, for the user who wants the keyboard as it left the factory, for
example to sell it.

- Asked in the window, behind a question that says what is lost, or with
  `kb7screen factory-reset <config> --yes`. Nothing else asks for it: the
  tray menu has no item for it.
- Commander stops the run, reads the names table, sends the one report
  (`a5 f2 00 00`, see "Factory reset" in `docs/PROTOCOL.md`), waits 3 s and
  reads the names table again.
- Then the ledger is emptied whole (every position released, every picture
  forgotten) and Commander stops using the keyboard, as after restoring the
  defaults. "Put Commander profiles back" ends that.
- The snapshot in `defaults/` is left as it is.

The approved texts, word for word:

```
FACTORY RESET
Erases everything on the KB7 and puts it back as it left the factory: buttons,
names, lighting effects, pictures and backgrounds.

[ Factory reset the KB7 ]
```

The question: `Factory reset the KB7? Everything stored on the KB7 is
erased, including what other software put on it. This can't be undone. Commander
then leaves the KB7 alone until you put your Commander profiles back.`, with
the buttons `Factory reset the KB7` and `Do not reset`; the focus starts on `Do not
reset`.

While Commander is not using the keyboard after a reset, the line above "Put
Commander profiles back" is `The KB7 is reset to factory settings. Commander
is not using it.`, and title bar, tray tooltip and status text say `KB7 on
factory settings`. The lead of the error line is `Could not factory reset
the KB7`.

### Where it lives in the window

A new tab **Defaults** on the KB7 page, after Profile. The approved
texts, word for word:

```
DEFAULTS
Keyboard defaults: the keyboard as it was before using Commander.
Saved 29 Nov 2026 · factory layout

[ Restore keyboard defaults ]     Commander leaves the KB7 alone until you put
                                  your Commander profiles back.

While Commander is not using the KB7:
The KB7 is on its defaults. Commander is not using it.
[ Put Commander profiles back ]   Your buttons, names, lighting and pictures go
                                  back on the KB7.

Pictures and backgrounds are not part of the defaults.
Save the keyboard as it is now as the defaults
```

The line under the explanation is one of:

- `Saved 29 Nov 2026 · factory layout`
- `Saved 29 Nov 2026 · the keyboard as Commander found it`, for a snapshot
  that is not the factory layout;
- `Commander did not see this keyboard before it changed it. The defaults are
  the factory layout.`, for the built-in defaults;
- `Commander saves the defaults the first time it puts buttons on the KB7.`,
  when there are none yet.

After "Keep the keyboard as it is" the line above the second button is
`Commander is not using the KB7.`

The notice about a changed keyboard is a bar at the top of the KB7 page, on
every tab: `The KB7 no longer has your Commander profiles. Other software
changed it, or it was reset.`, or with `Commander's last change to it did not
finish.` as its second sentence, and the buttons `Put Commander profiles
back` and `Keep the keyboard as it is`.

Title bar, tray tooltip and status text: `KB7 on keyboard defaults` after
restoring, `KB7 not in use by Commander` after keeping the keyboard as it
is. The tray menu has `Put Commander profiles back` while Commander is not
using the keyboard.

### Calls

Added to the narrow set: `defaults(device)` (date, kind, rest, changed),
`restoreDefaults(device)`, `putProfilesBack(device)`,
`saveDefaultsAgain(device)`, `keepAsIs(device)`, and for the factory reset
`factoryReset(device)`. `state()` carries `rest` and `changed` per device.

### Command line

`kb7screen defaults <config>` restores the defaults and sets the rest marker;
`kb7screen apply <config> --full` already puts everything on the keyboard
and also removes `defaults/rest`. `kb7screen restore` stays as it is.
`kb7screen factory-reset <config> --yes` sends the factory reset and sets
the rest marker; without `--yes` it only says what it would do.

## Testing

- Unit: saving the snapshot (complete or not at all), `kind` detection, the
  write order of restoring the defaults against the fake keyboard, ledger
  after it, the rest marker honoured by the run, the comparison at first
  connect.
- On the keyboard, from the factory state it is in now, with
  Swarm II closed: the checklist below.

### Measured on the keyboard

Measured on 2026-11-29, on our keyboard after a factory reset in
Swarm II, with the build before the rename to "defaults" (the same behavior
under the old names and texts):

- At the first start the comparison found the factory-reset keyboard changed
  and nothing was written.
- "Keep the keyboard as it is" (then called "Leave the keyboard as it is")
  saved a snapshot that was recognized as the factory layout: all sixteen
  tables equal to the embedded ones. Commander stopped using the keyboard.

Apart from the restore that failed, described under "As built", nothing else
is measured; every step of the checklist below is still open.

Factory reset: Swarm II's own reset is measured in captures 53 and 57 (see
`docs/PROTOCOL.md`). Commander's was tried once from the window, see below.

### Tried on the keyboard, 2026-11-29 evening

One keyboard, firmware V1.39 as its own screen shows it, from the window,
with Commander's log and a capture alongside. Times are from the log.

- Restore keyboard defaults (21:50, the order with a read between every
  keyboard event and table write): 17 s, two profiles written, three found
  equal and left alone. All sixteen tables then read back byte for byte
  equal to the saved defaults (own read-only program).
- Put Commander profiles back after that (22:13): 52 s, 13 pictures, stored
  lighting of two profiles, three names, no failed transfer.
- Factory reset (22:34, capture `58-commander-factory-reset-1`): 4 s; the
  names read `DEFAULT 01` to `DEFAULT 05` afterward, and the
  keyboard played its color wave again.
- Put Commander profiles back after the factory reset (22:36): 52 s, as
  above.
- Seen on the keyboard: after "Restore keyboard defaults" the keyboard went on
  showing the last lighting Commander had sent, not the effect stored in its
  `0x11` table (profile 0 holds a color wave, byte 4 `0a`; the others a
  still color, byte 4 `01`: as seen on profiles 1 and 2). What
  makes the keyboard play its own effect again short of a reset is not
  known.
- Not tried: a restart of the computer with the keyboard on its defaults,
  the notice after a reset in Swarm II with this build, the two command line
  commands, and the two earlier write orders are described under As built.

### Checklist on the keyboard

Not run yet as a checklist. No result below is measured; each is filled in
when its step has been done on the keyboard.

1. First start with a fresh folder: an apply saves a `factory` snapshot;
   `defaults/defaults.toml` says `kind = "factory"`; the sixteen files equal
   the ones in `factory-2026-11-29`.
   Result: open.
2. Apply the layout; Restore keyboard defaults in the window; `kb7screen read
   --profile N` and a new read of all tables compare byte for byte with the
   snapshot; the tray says "KB7 on keyboard defaults".
   Result: open.
3. Restart the computer: Commander still does not use the keyboard and opens
   nothing (no lighting, no profile switch).
   Result: open.
4. Save a change in the window meanwhile: "Saved. It goes on the KB7 when
   you put your Commander profiles back."
   Result: open.
5. Put Commander profiles back: buttons, names, lighting and every picture
   are on the keyboard again; the run starts.
   Result: open.
6. Reset in Swarm II, close it: the notice shows in the window and as a
   balloon; nothing is written until a choice; Put Commander profiles back
   sends every picture; a second reset and Keep the keyboard as it is makes
   Commander stop using the keyboard.
   Result: open.
7. `kb7screen defaults <config>` and `kb7screen apply <config> --full` with
   Commander quit.
   Result: open.
8. Light and dark, keyboard only, with a screen reader on the notice.
   Result: open.
9. Factory reset in the window, with buttons, a picture and a background of
   Commander's on the keyboard: the question shows and "Do not reset" changes
   nothing; after "Factory reset" the names read `DEFAULT 01` to `DEFAULT 05`,
   a new read of all tables equals the factory ones, the tray says "KB7 on
   factory settings"; note what happened to the pictures and the background.
   Then Put Commander profiles back, and `kb7screen factory-reset <config>`
   without and with `--yes` with Commander quit.
   Result: open.

## As built

Built 2026-11-29 and covered by unit tests; apart from the two facts under
"Measured on the keyboard" and the failed restore described below, nothing
here is measured on a keyboard yet. Where
the design above left something open or reads otherwise, this is what was
built.

The snapshot:

- Files and code use the keyboard's profile numbers 0 to 4 (`p0-buttons.bin`
  to `p4-lights.bin`). "It ends on profile 1" is the first profile, number 0.
- A snapshot exists when `defaults/defaults.toml` exists and loads;
  `defaults/` alone (it can hold only the two markers) is not one.
- The defaults are saved only from a keyboard Commander never wrote to:
  there is no snapshot and the ledger is untouched (no position, no slot with
  a known picture, no original, no name or lighting it manages). "The ledger holds no position" is not
  enough: after `kb7screen restore` on every profile, or once every button
  was removed, the names and stored lighting Commander wrote are still on
  the keyboard. Such a folder gets the built-in factory defaults.
- `kind`: all sixteen factory files are embedded, and `0x29`, `0x25` and
  `0x11` are compared byte for byte per profile, not "with the profile
  number set": the measured `0x11` tables differ per profile in bytes 4 and
  7 as well. Whether profile 0's values there are factory or a trace of
  profile 0 being active when it was read is not measured; another keyboard
  may read `found` although it is factory, which only changes a label.
- The names table is compared by its five names, because the bytes after a
  name's NUL are leftovers. The snapshot stores and writes the bytes as
  read.
- The built-in defaults zero-fill each name field after its name, and are
  saved to `defaults/` with `kind = "builtin"` when they are first restored,
  so they stay the defaults once the ledger is empty.
- A lost ledger looks like a keyboard never touched: with no snapshot, the
  next apply saves Commander's own layout as the defaults (`found`).
  Accepted; "Save the keyboard as it is now as the defaults" is the way out.
- "Save the keyboard as it is now as the defaults" is allowed while the
  Commander profiles are on the keyboard. The question then adds "The KB7 has
  your Commander profiles now.", only when defaults exist. The replaced
  snapshot is kept in `defaults/replaced-<date>/`. When the new snapshot
  cannot be written, the old files are moved back and the old defaults stay.
- `internal/defaults` writes `defaults/` itself, as the ledger and the
  request file have their own writers; the "One writer" invariant in
  `docs/DEVELOPMENT.md` says so.

The three markers in `defaults/` (the third, `owed`, since 2026-12-08):

- `defaults/rest` holds one word, how Commander came to leave the keyboard
  alone: `defaults` (the defaults were restored), `asis` (the keyboard was
  kept as it is) or `factory` (the keyboard was factory reset). An empty
  marker, or one with another word, reads as `defaults`. Tray and title bar
  say "KB7 on keyboard defaults", "KB7 not in use by Commander" or "KB7 on
  factory settings".
- `defaults/changed` holds one word, why the notice is up: `found` (the
  comparison found the keyboard changed) or `unfinished` (work of
  Commander's on the keyboard did not finish: restoring the defaults that
  failed or was stopped, putting the profiles back that failed). Every change
  of the notice is written to it and it is read at start, so the notice is up
  again after a restart without a new comparison, also when the ledger holds
  no position. A marker with another word, or one that cannot be read, counts
  as `found`.
- `defaults/owed` says that a save to the KB7 did not reach it (an Apply
  that failed after the configuration loaded); it holds the word `save`,
  and only that it is there counts. Commander writes the save again by
  itself once the keyboard answers (see `docs/design/commander-gui.md`, "A
  save that did not reach the KB7"). An Apply that works removes it, and
  so does going to rest; one found at start together with the rest marker
  is removed. One that cannot be read counts as there: trying the save
  again only writes what the folder holds.
- A rest marker that is there and cannot be read counts as one that is
  there: no run is started, the phase is `resting`, and the error says
  "Commander can't tell whether it may use the KB7: ...; it leaves the KB7
  alone". The status then reads "KB7 on keyboard defaults", as it does for
  every marker without the word `asis`. The command line refuses every apply
  then, `--full` included.
- Only `internal/defaults` writes the two markers.

Restoring the defaults, not using the keyboard, and putting the profiles
back:

- The defaults are written in the order an apply writes a layout, with
  apply's own steps, and only what the keyboard does not hold already is
  written. First, for each profile 0 to 4: read its `0x29` and `0x25`; when
  both equal the snapshot's byte for byte, nothing is written and the profile
  is not switched to; otherwise switch to it, read its `0x29` once more,
  write `0x29`, write `0x25`, wait for the redraw request. Either way the
  ledger then releases that profile and is saved. Then, for each profile 0 to
  4: read its `0x11`, and only when that differs in any byte from the
  snapshot's, switch to the profile, read its `0x29`, and write the
  snapshot's `0x11`. Last, the names table is read, and the snapshot's is
  written only when one of the five names differs. It ends on profile 0 when
  it switched at all; a keyboard that already held everything gets reads
  only. A stop is honoured before a profile of either pass and before the
  names.
- The rule behind that order: no table (`0x29`, `0x25`, `0x11`, `0x16`) is
  written directly after an event of the keyboard, which is a profile
  confirmation or a redraw request; a table read comes between them. Every
  switch is therefore followed by a read, in an apply too. The measurements
  are in `docs/PROTOCOL.md` under "Reading configuration"; what the keyboard
  is busy with after an event is not known.
- Two earlier orders failed on our keyboard on 2026-11-29. The first
  build wrote the names right after the notifications report and each
  profile's `0x11` right after its `0x25`: both writes came 1 ms after a
  redraw request, each left the status read unanswered for about 5 s, and the
  switch to profile 1 sent 2 ms after the keyboard answered again was lost
  (capture `54-commander-restore-defaults-1`). The second moved the stored
  lighting to a pass of its own and the names to the end, and waited for the
  redraw request after a switch: at 21:32:51, with the keyboard on profile 0,
  its `0x29` went out right after the redraw request that follows the
  notifications report, and the `0x25` after it hung for 5 s. The wait after
  a switch is removed again, as it made a table follow a redraw request.
- The order as built now is covered by unit tests only, whose fake keyboard
  refuses a table written after an event with no read in between: it has not
  been run on a keyboard.
- A profile that was written is reported as written, one that already held
  its `0x29` and `0x25` as kept; both are logged. A failure in the second
  pass or at the names leaves every profile released; the error names the
  profile's stored lighting or the profile names. Running it again writes
  only what the keyboard does not hold yet.
- Restoring the defaults before Commander ever wrote (no snapshot, untouched
  ledger) saves the snapshot, writes nothing and makes Commander stop using
  the keyboard.
- Restoring the defaults that fails: Commander keeps using the keyboard, the
  run starts again, and the notice of a changed keyboard is raised, with the
  reason `unfinished`. The ledger releases each profile as it is written, so
  it stays true after a failure. When it failed before any table was sent
  (Swarm II runs, the keyboard was not found), the keyboard is as it was and
  no notice is raised. Putting the profiles back that fails raises it in
  every case: Commander uses the keyboard again and the keyboard does not
  hold the layout.
- The rest marker is honoured by the supervisor: while it is there it starts
  no run (phase `resting`), so nothing opens the keyboard; `kb7screen run`
  behaves the same.
- Put Commander profiles back removes `defaults/rest` first and then applies.
  When that apply is refused or fails, Commander uses the keyboard and the
  notice offers "Put Commander profiles back"; the failure is kept in
  `defaults/changed` (`unfinished`), so the notice is up after a restart too.
  A configuration that does not load is refused before the marker is
  removed.
- The command line has the other order: `kb7screen apply --full` with the
  marker there applies first and removes `defaults/rest` only when the apply
  worked. A failure leaves the marker and its error ends with "Commander
  still leaves the KB7 alone". No process is there to show a notice, so
  leaving the keyboard alone is the safe state to fall back on.
- `kb7screen defaults` that fails or is stopped after its first table was
  sent has no such state to fall back on: it sets `defaults/changed` to
  `unfinished`. A `kb7screen defaults` or `kb7screen apply` that worked
  removes that marker.
- `kb7screen apply` without `--full` is refused while the marker is there
  and names `--full`; the refusal says "the KB7 is on its defaults and
  Commander is not using it" or "Commander is not using the KB7".
- An Apply asked from the tray meanwhile ends in the note "Commander is not
  using the KB7. Nothing goes on it until you put your Commander profiles
  back." The window keeps its own line after a save.

The notice:

- The comparison at the first connect is asked of every new run until one
  has reported, so a reload before the keyboard was connected does not lose
  it. Names are compared only for profiles whose layout has a name. It is
  skipped for a keyboard Commander never wrote to (the ledger holds no
  position). A comparison in which a table could not be read and no
  difference was seen is made again at the next connect.
- The bar's second sentence follows the reason: "Other software changed it,
  or it was reset." for `found`, "Commander's last change to it did not
  finish." for `unfinished`. The balloon uses the same sentence.
- "Put Commander profiles back" is the `putProfilesBack` call: while
  Commander uses the keyboard it is an apply with every picture sent again.
- A request is looked at when Commander comes to carry it out, not when it
  was asked. "Keep the keyboard as it is" is carried out only while the
  notice is up and Commander uses the keyboard; "Put Commander profiles
  back" while Commander uses the keyboard only while the notice is up.
  Otherwise the request is dropped with a line in the log. `kb7screen apply
  --full` stays the way to send every picture without a notice.
- The window sends no request twice: after Commander took one, the buttons
  stay busy until the state shows it (work on the keyboard, Commander no
  longer using it, a change of the notice, an error), for at most 15
  seconds.
- Any apply while the notice is up sends every picture again and ends the
  notice when it worked; a save is the user asking. Whether every picture
  is sent, and whether restoring the defaults doubts the picture slots, is
  decided after the run has stopped, so a comparison reported during the
  stop counts.
- After "Keep the keyboard as it is" the ledger is emptied whole on purpose
  (every position released, every picture forgotten), so it is untouched
  again, with a snapshot present by then.
- The tray shows a balloon ("KB7 changed") and sends the user to the
  window for the choice; its menu gains "Put Commander profiles back" while
  Commander is not using the keyboard. The balloon is left out then.
- After a choice that failed, the bar shows the error under its buttons;
  an error that was there before the choice is left out.

The factory reset:

- The steps are those under "Factory reset" above: a stop is honoured only
  before the first read; the names read after the reset go into the log
  ("names after the reset: DEFAULT 01, ..."). Nothing is retried, and no
  table is written: restoring the defaults and the reset share no code path,
  and a unit test for each pins that the first never sends the report and
  the second sends exactly one and no table.
- The 3 s are the wait as built: in the captures the keyboard took the next
  command 2.7 s after the reset, and nothing shorter was measured.
- It is carried out like restoring the defaults: the run is stopped, the
  status is "working on the KB7", and Swarm II must be closed. When it
  worked, `defaults/rest` is set to `factory`, the notice of a changed
  keyboard ends, and the outcome is the note "the KB7 is reset to factory
  settings" (a balloon with the title "Commander").
- When it failed before the reset was sent (Swarm II runs, the keyboard was
  not found or did not answer the first read), nothing changes: the error
  is "the factory reset did not start: ..." and the run starts again unless
  Commander was not using the keyboard.
- From the moment the report is handed to the keyboard the reset counts as
  sent, also when that write itself failed: the keyboard may have been
  reset. A failure from then on (the write, or no answer to the read after
  the wait) leaves a keyboard nobody knows the contents of: the ledger is
  left as it was, the notice of a changed keyboard is raised with the reason
  `unfinished`, and the error is "the factory reset was sent, but the
  KB7 isn't responding." (the reason goes to the log). The choice in the notice, or a
  second factory reset, settles it.
- It can be asked while Commander is not using the keyboard; the rest then
  becomes one on factory settings. A request is not dropped when it was
  asked twice: the window's guard against sending a request twice is what
  keeps that from happening.
- `kb7screen apply` without `--full` after a reset is refused with "the KB7
  is on factory settings and Commander is not using it; kb7screen apply
  <config> --full puts the Commander profiles on it again". `kb7screen
  apply --full` and "Put Commander profiles back" end this rest as any
  other; every picture is sent, as the ledger is empty.
- `kb7screen factory-reset <config> --yes` checks in the order of `kb7screen
  defaults`: the folder, Swarm II, the run lock, the ledger, the keyboard.
  When it worked it prints "The KB7 is reset to factory settings." and the
  line about `kb7screen apply <config> --full`. When it failed after the
  reset was sent it sets `defaults/changed` to `unfinished`, as `kb7screen
  defaults` does.
- With an empty ledger and no snapshot, the next apply saves the keyboard as
  it is then as the defaults: after a reset that is the factory layout.
- Texts not approved word for word: the two errors and the refusal
  above, the note, and what `kb7screen factory-reset` prints without
  `--yes` ("kb7screen factory-reset would factory reset the KB7: it erases
  everything on the keyboard and puts it back as it left the factory:
  buttons, names, lighting effects, pictures and backgrounds, also what
  other software put on it.", the line about `apply --full`, and the error
  "this erases everything stored on the KB7 and cannot be undone; add --yes
  to do it").
- The window's explanation names pictures and backgrounds among what is
  erased. That is the approved wording of what a factory reset is for; what
  is measured after Swarm II's reset is the names and the sixteen tables
  only.

The window, the tray and the calls:

- The `device` argument of the six calls is optional and, when given, must
  be `kb7`.
- `state()` also carries for the device `restKind` (`defaults`, `asis`,
  `factory` or empty) and `changedBy` (`found`, `unfinished` or empty), and
  `errorFrom`, which is `defaults` when the error is that of work for the
  defaults, and stays so for as long as the states that follow carry the
  same error text.
  The Defaults tab shows the state's error as the failure of its request only
  then, or, for "Put Commander profiles back", which is an apply, when it is
  not. The answer of `defaults(device)` carries `restKind` too.
- The line after a save while Commander is not using the keyboard is a line
  of its own above the save bar. The Buttons, Lighting and Profile tabs then
  leave out their own line about putting something on the KB7.
- The tray shows no "Applying buttons and lighting" balloon for work for the
  defaults, and the outcome of that work has the title "Commander", also
  while the run goes on.
- While Commander works for the defaults the status is "working on the KB7",
  not "putting buttons on the KB7": the KB7 item of the sidebar, the title
  bar and the tray tooltip show it. Restoring the defaults says how far it
  is ("Restoring keyboard defaults: profile 2 of 5"), which then takes the
  place of that status, and the window shows it in the dialog that holds
  the window while Commander works on the keyboard (see "Progress of work on
  the keyboard" in `commander-gui.md`).
- Texts not approved word for word: the questions ("Restore the
  keyboard defaults? The buttons, names and stored lighting of the KB7 go
  back to what they were before using Commander. Pictures and backgrounds
  stay as they are. Commander then leaves the KB7 alone until you put your
  Commander profiles back." and "Save the keyboard as it is now as the
  defaults? What is on the KB7 now becomes the keyboard defaults. The
  defaults saved before are kept in the configuration folder."), their
  buttons ("Restore keyboard defaults" and "Do not restore"; "Save as the
  defaults" and "Keep the defaults"), the line under the KB7 item of the
  sidebar ("on keyboard defaults", "not in use by Commander"), and the leads
  of the error lines ("Could not restore the keyboard defaults", "Could not
  put the Commander profiles back", "Could not save the keyboard defaults",
  "Could not read the keyboard defaults", "Could not keep the keyboard as it
  is").

The texts, 2026-12-01:

- The texts a user reads now follow [`docs/UI-TEXT.md`](../UI-TEXT.md).
  The texts quoted above are as they were built and stay as the record of
  that.
- "Keyboard defaults" became "default settings", "the Commander profiles"
  became "your Commander settings" and "factory layout" became "factory
  settings". The buttons are "Restore default settings", "Restore Commander
  settings" (on the tab, in the notice and in the tray menu), "Keep the KB7
  as it is" and "Save as default settings"; the
  button of a question that changes nothing is "Cancel".
- The tab opens with "Default settings: the KB7 as it was before using
  Commander." The status at rest is "KB7 on default settings", and the
  progress line "Restoring default settings: profile 2 of 5".
- The notes and errors read "The KB7 has been restored to its default settings.", "The KB7
  stays as it is.", "The KB7 is on factory settings.", "Commander is not using
  the KB7. Nothing goes to it until you restore your Commander settings.",
  "Could not restore the default settings. ...", "Could not save the default
  settings. ..." and "Could not factory reset the KB7. ...".
- `kb7screen defaults` ends with "The KB7 is on its default settings
  (factory settings)." and reports "default settings restored: profile N".
- Call names (`putProfilesBack`, `restoreDefaults`), the words in the
  markers and the command names (`kb7screen defaults`, `kb7screen
  factory-reset`) did not change.

## Open for the implementation

- The exact wording of dialogs, in the tone of the existing window.
- Whether the factory tables are embedded as bytes or built from the
  measured pattern.
- How the bar and the tab look, within the existing look.
