# The KB7's screen timeout in Commander

Status: approved by the owner on 2026-12-01 (layout, behaviour and the
first texts); the texts for a failed save are proposed below. Not built.

## Intent

The KB7 turns its touchscreen off when it has not been touched for a while.
Swarm II lets the player choose how long, 1 to 30 minutes. After the factory
reset of 2026-11-29 the owner found the screen turning off sooner than he had
it (about 5 minutes, by his account), and Commander had no way to set it. He
wants to choose it in Commander, and keep it.

## What is known

From capture `59-swarm-screen-timeout-1`, written up in docs/PROTOCOL.md
under "Screen timeout: report `0x0d`":

- The setting is feature report `0x0d`, 20 bytes; byte 2 is the timeout in
  minutes. It belongs to the whole KB7, not to a profile.
- Swarm II reads it after the selector write `05 00 ba 00` (the one that
  also gives the names, `0x16`), and writes it back whole with only byte 2
  changed, followed by the status read.
- Whether the value survives a replug or a restart of the PC is not tested.
- What counts as use, according to the owner: touching the screen.

## Goals

- A Screen tab on the KB7's page, between Profile and Defaults, with the
  timeout as a list of 1 to 30 minutes.
- It opens with the value the KB7 has now.
- Save stores the value in the configuration folder and writes it to the
  KB7. It is part of the player's Commander settings: whenever Commander
  starts using the KB7 (start, replug, Restore Commander settings, after a
  factory reset once the player restores the Commander settings) the KB7 gets
  it again.
- The KB7's default settings keep the value Commander found, and Restore
  default settings writes it back.

## Non-goals

- Any value Swarm II does not offer, such as "never".
- The other bytes of the report (`08 00 0f 64 00 01`), whose meaning is not
  known.
- Detecting that other software changed the timeout (the notice "The KB7 no
  longer has your Commander settings" does not look at it).

## Approaches

1. **The loop writes it, the way it writes the mixer page.** The loop that
   owns the open keyboard reads report `0x0d` once each time the keyboard is
   ready, and writes the saved value when it differs. Saving from the window
   writes the file and reloads, which restarts the loop, as other saves do.
   The read before the write is the table read the KB7 needs between one of
   its events and a write. Chosen: it is the same path as every other
   setting that Commander keeps on the KB7, and it costs one read per
   connect.
2. A separate job of the supervisor that stops the loop, writes the report
   and starts the loop again. Rejected: a second way to write to the KB7, for
   one byte.
3. Writing it only as part of Save to the KB7 (the apply of buttons and
   pictures). Rejected: a change of the timeout would send every table again.

## Design

### Configuration folder

`kb7/settings.toml`, beside the mouse's `g703/` folder. Absent, or without
the key, means Commander leaves the timeout as the KB7 has it.

```toml
# Settings of the KB7 that are not per profile.
[screen]
off_after = 30 # minutes, 1 to 30
```

A value outside 1 to 30 is a configuration error, reported as other
configuration errors are. The folder check that notices files changed by
hand also looks at `kb7/`.

### Keyboard and loop

- `keyboard.ReadScreen` selects the names table (`05 00 ba 00`), checks the
  ready reply and reads report `0x0d`; `keyboard.WriteScreen` writes the
  report back whole and checks the status reply, as `WriteNamesTable` does.
- The loop reads the report once after the keyboard is ready on a profile,
  between two lighting sets, not while a lock key is held, and not while
  Swarm II has the keyboard. When a value is saved and differs, it writes it
  right after that read. Each outcome is logged once per connect.
- `run.Status` carries the minutes the KB7 has (0 while not known) and
  whether the read or the write failed.

### Default settings

The snapshot of the default settings gains `screen.bin`, report `0x0d` as
read when the snapshot is taken. Restore default settings writes it back
when it is there. Snapshots taken before this change have none; restoring
them leaves the timeout as it is.

### Window

The Screen tab, as approved:

```
Turn off screen after
[ 30 minutes          v ]
The KB7 turns its screen off when it has not been touched for this long.
This applies to all profiles.
                                             [ Save ]
```

| Place | Text | Status |
|---|---|---|
| Tab | Screen | approved |
| Heading | Turn off screen after | approved |
| List | 1 minute, 2 minutes ... 30 minutes | approved |
| Explanation | The KB7 turns its screen off when it has not been touched for this long. This applies to all profiles. | approved |
| Button | Save | approved |
| While the KB7 gets it | Saving to the KB7 | approved |
| The read failed | Could not read the screen settings of the KB7. | approved |
| The write failed | Saved. Could not save to the KB7: it did not answer. Commander tries again when the KB7 is connected again. | proposed |
| The KB7 is not connected | Saved. It goes to the KB7 when it is connected. | proposed |

The approved "Could not save. The KB7 did not answer. Nothing has been
changed." does not fit: by then the value is already saved in the
configuration folder, so something has been changed, and Commander writes
it at the next connect.

## Left to the builder

Names of functions and fields, the tests, and how the tab learns the value
(from the state the window already receives).
