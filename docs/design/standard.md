# Standard: the keyboard as it was, and Commander back on

Status: proposed, not built. Written 2026-11-29.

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
- On the keyboard, by the owner, from the factory state it is in now:
  first start takes a `factory` snapshot; apply; Back to standard; read the
  tables and compare them byte for byte with the snapshot; restart the
  computer and see Commander stay at rest; Commander back on; reset in
  Swarm II and see the notice.

## Left to the builder

- The exact wording of dialogs, in the tone of the existing window.
- Whether the factory tables are embedded as bytes or built from the
  measured pattern.
- How the bar and the tab look, within the existing look.
