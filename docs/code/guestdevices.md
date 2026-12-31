# guestdevices

What Commander does with `commander-devices`: when the program runs, which device is which unit,
and what the window hears. [`guest`](guest.md) runs the program and knows its messages,
[`unit`](unit.md) makes a device module of a description. This package joins the two. It knows no
device by name. `makers.go` has the USB vendors and the names of the families.

- `core.go`, `there.go`: the core. It has all the state and all the rules, and no goroutine, lock, clock,
  or pipe. `step` takes one thing that happened, with the time, and gives back what to do,
  in order. `happened.go` lists both.
- `hear.go`: one status of the program to one `unit.Status`. `take.go`: a found device to a
  `layout.Unit`, and lighting to settings.

## When the program runs

It is needed when one of these is true:

- a device that comes as data is on, remembered or found. It doesn't have to be plugged in;
- a USB device of a known vendor is plugged in that the program didn't have on a list yet. So a headset, or a
  device that is turned off, starts it once and doesn't keep it running.

| What | How |
|---|---|
| What is plugged in | read at the start, 500 ms after the last change that Windows reports, and once more 3 s after that. When the changes don't end, every 5 s. `device.PluggedIn` opens nothing |
| A list by the program | when it starts to run, and after each look. One at a time, and one more after it when something changed meanwhile. After an error again after 5 s |
| A look that fails | counts as one unknown device, once. A needless start is better than a dead device |
| Not needed anymore | it stops after a whole minute, because a cable can move |
| Needed again during a stop | it starts when the old one has ended |
| Off, because it ended too often or can't be started | only something from outside makes it try again: a USB device that wasn't there before, a device that is turned on in Settings, or the file that was fetched |

## Which device is which

- A `guest.Place` is a device of one run of the program. One key has one link. A second device with the same
  key waits, and gets the link when the first one goes.
- After a crash the links stay, because `guest` says `silent` for each. A device that is found again gets a new
  link. One that isn't on the next good list is taken.
- `found` counts only while the program runs. Its events come in order, so what comes before the next
  `running` is old.
- When the program is off, every device that was found, or whose maker's USB device is there, is `Lost`
  with `Failed`. When the file is missing they aren't: the window then names the file.

## What a state is for the window

`hear_test.go` has the table, and fails when `crates/wire/cases/kinds.json` gets a word without a row.

- `opening` and `paused` keep the last trouble, or its notice would blink at every wake.
- `held` without a reason isn't given as held: the window would name the maker's program without knowing it.
- `firmware` is remembered per device until the next `ready` without it.

## The search

`TestNoOrderOfWhatHappensBreaksARule` lets a pretend program, a pretend USB, and a user do things in a random
order, a million steps, against the rules in `judge_test.go`. The judge takes nothing from the core. Change
both when a rule changes. The test names the seed when it fails:

```sh
COMMANDER_SEARCH_SEED=<seed> go test -count=1 -run NoOrder ./internal/guestdevices
COMMANDER_SEARCH_TIME=1m go test -count=1 -v -run NoOrder ./internal/guestdevices
```