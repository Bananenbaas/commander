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
- `n` counts the events of a device from `found` on, over all its uses. An event
  with an older `gen` does nothing, but its `n` counts.
- A press above 200 in a second isn't sent, but it takes its number. The gap tells
  Go to release the keys. The sender must send a `status` right after it, or the
  gap is only seen at the next event.
- `gen` goes up at each `use`, and the first event that has one is the first
  `status`. `found` and `gone` have none.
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
| `talk.jsonl` | `steps` between Go and the program, and how it `ends`. A `detail` of `""` means any text |
| `paper.jsonl` | three saves and streams of devices that haven't moved yet |

Text that JSON can't hold, or that is long, is a list of pieces: a text, `hex`, or
`repeat` with `times`.

**Keys never stay down** is `keys.jsonl`. A step is a line from `go`, a line from
`rust`, or something that `happens`: `sleep_next`, `ping_late`, `process_ended`,
`thread_quiet`. `release` says for which devices Go releases the keys at once,
and `ignore` that the line does nothing else. The logic is on the Go side. The
Rust test only shows that the cases follow from one set of rules.

**`paper.jsonl`** says what isn't there. A step with `missing` has no message yet.
None of the three devices fits: the KB7 save lacks the settings of its buttons and
a way to have Go note what was written, the volume mixer lacks its levels in both
directions, and the G703 save lacks its settings and what the edit started from.
The pieces of big data do fit.
