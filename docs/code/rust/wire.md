# wire

The messages between Commander (Go) and `commander-devices` (Rust). One JSON
object per line, in UTF-8. The code has the types and the limits,
`crates/wire/cases/` has the contract. The tests of both languages read the same
cases, so a change to a message starts there.

## Rules that the types don't show

- Every call has `id`, `within` and `args`, also when `args` is `{}`. An answer
  has `id` and either `result` or `error`. `result` is `{}` when there is nothing
  to say. `null` is never the same as a missing key.
- Each side numbers its own calls. So the number alone doesn't say whose call it
  is: a line with `call` is a question, a line with `result` or `error` is the
  answer to a call of the reader.
- `error` without `id` is about a line that couldn't be read. A line with `error`
  is never answered, or two confused programs would keep answering each other.
- `not_allowed` is for a call that doesn't exist, or not from this side or at this
  moment. `bad_args` is for everything else that is wrong with a line. `protocol`
  is only for a `hello` with another number, also when its other keys are unknown.
- `detail` is for the log. It is cut at 300 bytes, and nothing may depend on its
  text.
- A line of more than 64 KiB is refused, and reading goes on after it. Its `id`
  isn't known, so the call only ends by its own time. A line of more than 1 MiB
  ends the connection.
- A line that goes deeper than 100 lists and objects is refused before it is looked at,
  so its `id` isn't known either.
- A name, such as a level or a state, is a text and nothing else. A line with nothing but
  spaces, tabs, form feeds and `\r` is empty. Other bytes make it a line.
- `n` counts the events of a device from `found` on, over all its uses. An event
  with an older `gen` does nothing, but its `n` counts. The highest one counts: an event
  with a number that was there already does nothing, except that the keys are let go.
- A press above 200 in a second isn't sent, but it takes its number. The gap tells
  Go to release the keys. The sender must send a `status` right after it, or the
  gap is only seen at the next event. Of presses that are left out in a row, only the
  first needs one: after that no key is down.
- After a `fault` of a device no press counts until its next `ready`. A `fault` without a
  device means that the program ends.
- **Sleep.** After the answer to `sleep` a device sends no `ready` until the PC is awake.
  After every wake, by a `wake` or by the program's own clock, each device in use sends a
  `status` once more, also when nothing changed. Without it its presses don't count.
- **A stored write.** `critical_ms` in the answer to `ping` is how long the writes can still
  take of every `save` that was read before that `ping`, also of one that has to wait,
  and of a device that is gone. A `release` during a write closes the device after it. The
  program itself also ends only after a stored write is over: at a `stop`, when its input
  closes, and when it fails.
  - A write that runs over its estimate, or nearly does, counts for 3 s
    (`LEAST_TOLD_OF_A_WRITE`). Commander asks once a second, and an answer can be a second
    late. With less than 2 s its time could run out between two answers, and it would end
    the program in the middle of the write. The third second is for a busy PC. For the same
    reason a `save` needs a `within` of at least 3 s.
  - The answer to a `save` comes after its last write, also when that is after `gone` or
    later than the call could wait. A write that isn't over 180 s after it began is told as
    `unknown`. From then on it doesn't count, and the program can end.
- **Order.** The calls of one device count in the order in which they were sent. Two things
  look different from outside. A `save` goes before an `apply` that still waits, but never
  before a newer `rev`, so the device ends up with the same settings. And answers can come in
  another order: `resume` is answered at once, and an earlier `pause` only when the old
  handle is closed. A `release`, `pause` or `sleep` calls off what hasn't begun, also a
  `save`.
- **How many can wait.** At most 4 calls of one device, 4 of `sleep` and 4 of
  `devices_changed`. One more gets `busy`. The list for a `devices_changed` that was `busy`
  is still made. An `id` that is still open can't be used again: that is `bad_args`, and
  the first call goes on. That counts for every call, also for `hello`, for a `stop`, which then
  stops nothing, and for a line that is wrong in another way.
- `gen` goes up at each `use`, and the first event that has one is the first
  `status`. `found` and `gone` have none.
- **A unit is one device at one place.** When it is unplugged or moved to another port, it is
  `gone`, also when it was paused or refused, and what is there then gets a `found` with a new
  unit. Of two alike only one has a unit. When that one is unplugged, the other gets a new one, and
  Commander has to send it its settings.
- **The names in `found` are for the window.** `maker` is the name people know, `family` is
  the name in the code. `software` is the program of the maker that can hold the device, by the
  same name as the reason `maker_software`. `stays` says that it keeps running in the system tray
  after its window is closed, and that its icon there has a menu with Exit. It is false until
  somebody saw that. For NZXT CAM it is true without that, see [`family-nzxt.md`](family-nzxt.md#in-commander).
- **`use`** is answered at once. Whether the device opens comes as a `status`. As long as
  an older use isn't `closed` it gets `busy`.
- **The `status` decides whether a device can be changed, not `found`.** `access` in `found` is
  about the model, and is said before anything is asked. `write` there means that the model can
  get settings on the firmware somebody tried.
  - A `status` that is `ready` with the reason `firmware` means that the device has other
    firmware. The version is in `firmware`. It is in use and can be read, and gets nothing that
    changes it. Treat it as a device with `access` `read` until it is `gone`, or until a `ready`
    without that reason.
  - Until then every `apply` and `save` gets `not_allowed`, also while the device is `held`,
    `silent` or `paused`, and there is never a `rev`. Sending it again doesn't help. After a new
    `use` of the same device this counts again from its first `ready`. Before that another
    error can come, and still nothing is sent.
  - Settings that came in before that `status` are dropped, also when their answer said that they
    were kept. An `apply` or `save` that still waits gets `not_allowed`, right after the `status`.
  - The reason is there only while the device is `ready`. In another state `reasons` says why it
    is in that state, so remember this one until the next `ready` or `gone`.
  - A `ready` without the reason can follow for the same unit, with another version in `firmware`:
    the device was updated while no list showed that it was away. It has no settings then, and
    those from before were dropped with their `rev`, so send them again.
  - A device with `access` `read` tells the version of its first answer after `found`. That one can
    be old after such an update.
- **`apply`** is always the wanted whole. A zone that isn't named goes dark. In a
  `lighting_controller` it is left as it is: nobody set that channel yet, and a new fan shouldn't
  go dark because of a color on another one.
  - Settings that fit are kept, also when the answer is an error: `held`, `no_answer`,
    `refused`, or `not_allowed` for a device that is paused or asleep. They are shown as
    soon as that is possible, and `status` then has their `rev`. Nobody has to send them
    again. After `failed` only a new `use` helps, and that starts without settings. For a device
    with the reason `firmware` nothing is kept, see above.
  - When the device says no to a frame while newer settings wait, only the call of that frame gets
    `refused`. The `status` is then `opening` and not `refused`, and the newer call gets its answer
    when its settings are shown. After a no to a `save` the device goes back to the settings
    of the last `apply` in the same way.
  - `busy` means that a stored write takes longer than the call could wait. Those settings
    are kept too.
  - Only the newest one that waits is shown. An older one gets `{}` at once, as if it had
    been shown. So `{}` means: the device has these settings, or newer ones took their
    place.
  - `rev` never goes down within one use. An older `rev`, or the same with other settings,
    is `bad_args` and isn't kept. The same settings again are answered without a packet.
  - The `status` with the new `rev` comes before the answer.
- **`status`** has `rev` only while the device has those settings. It is gone in every
  state but `ready`.
  - `lighting` in its `parts` has the zones that have something connected now. An empty list
    means that nothing is connected. Without `lighting` nobody knows: the device wasn't asked, or
    it can't tell. `found` always has every zone, so the settings of a zone keep their place.
  - A zone with nothing connected may be in `apply`. Its settings count, and it gets no packet.
  - A zone with `untried` in `found` is a part on which nobody saw a color work. `status` names it when
    something is connected to it. An `apply` or `save` that names it is `bad_args`. The key is left out
    when it is false.
- **`release`, `pause` and `sleep`** are answered when the handle is closed, also the one of an
  earlier use or connection of that device. If a device hangs, `no_answer` comes a little
  before the call's own time is over. After `failed` the handle can't be closed at all, and
  every later `sleep` gets `failed` too. A later `use` of that device is `silent` from its first
  `status` on. A `release` of a use that is over already is `{}`.
- **`resume`, `wake` and `devices_changed`**: the first two are answered at once, and the
  `status` follows. `devices_changed` is answered after the `found` and `gone` that came
  of it. Only those of a device that takes more than 1 s to be listed can come later than the answer.
  Lists are made at least 250 ms apart. A device that was lost while it is still on
  the list is found again after 2 s.
- **`skip`** in `hello` and `devices_changed` has the USB numbers that may not be listed, such as `1532:ff02`.
  It is only there when there are some. Each one takes the place of the one before, so a
  `devices_changed` without it lists everything again. The list after a wake keeps to the last one. A device that was
  found under such a number is `gone`.
- `picture`, `down`, `read` and `blob` get `not_allowed` for a device that has no use for
  them. No device has one yet.
- `blob`, `keep` and `picture` carry at most 32 KiB, in standard base64 with its
  `=` signs, as Go's `encoding/json` writes `[]byte`. Pieces count from 1.
- The reader never holds more than one line. What `serde` makes of a line can take
  more: about 2 MiB for the worst line, a list of zeros in a part. That is an
  estimate, not a measurement.
- `Object` in `object.rs` is there because `serde` also takes a list where a
  struct is expected. Without it, `["quit"]` would be a `stop`.

## The cases

Every `.jsonl` file has a license line first, then one case per line. `case` is
its name.

| File | Each case has |
|---|---|
| `kinds.json` | not cases, but every closed list, the limits, who sends which call, and the time it gets |
| `good.jsonl` | `from`, `line`, and for a result `to`, the call it answers. Reading and writing it again gives the same JSON |
| `wrong.jsonl` | `from`, `text`, and the `code` it is refused with. `id` is there when the answer must have it |
| `reader.jsonl` | `input`, the lines that come `out`, and how it `end`s: `closed`, `cut` in the middle of a line, or `too_long` |
| `keys.jsonl` | `steps`, see below |
| `talk.jsonl` | `steps` between Go and the program, and how it `ends`. A `detail` of `""` means any text. `happens` is something at the pretend computer, which has one made-up keyboard: `plugged_in`, `unplugged`, `maker_software_starts`, `maker_software_ends` |
| `odd.jsonl` | `from`, `text`, and for a result `to`. `code`, `id`: how it is refused. `unanswered`: it has an `error`, so nobody answers it. `misfit`: it is read, but the result isn't one for `to`. Without these it is a good line |
| `paper.jsonl` | three saves and streams of devices that haven't moved yet |

Text that JSON can't hold, or that is long, is a list of pieces: a text, `hex`, or
`repeat` with `times`.

**`odd.jsonl` is made, not written.** `TestTheOddCasesFollowFromTheGoodOnes` in
`internal/guest` takes every good line and changes one thing: a key twice, `null`, another
type, capitals, odd numbers, spaces. It writes down what Go makes of each, and both sides
test that. A change that has nothing to do with the kind of key is kept once. After a
change of `good.jsonl` the test fails until the file is made again:

```sh
COMMANDER_ODD_CASES=1 go test -count=1 -run OddCases ./internal/guest
```

With `all` it keeps every change of every line, about 9,300. Use that for one run of the
Rust tests after a change to a reader, and make the file again with `1`.

**Keys never stay down** is `keys.jsonl`. A step is a line from `go`, a line from
`rust`, or something that `happens`: `sleep_next`, `stop_next`, `ping_late`,
`process_ended`, `thread_quiet`. `release` says for which devices Go releases the keys at once,
and `ignore` that the line does nothing else. A press is passed on, unless `ignore`
or `blocked` is there. The logic is on the Go side. The
Rust test only shows that the cases follow from one set of rules.

**`paper.jsonl`** says what isn't there. A step with `missing` has no message yet.
None of the three devices fits: the KB7 save lacks the settings of its buttons and
a way to have Go note what was written, the volume mixer lacks its levels in both
directions, and the G703 save lacks its settings and what the edit started from.
The pieces of big data do fit.
