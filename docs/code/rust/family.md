# family

What every brand of devices shares. A brand is a crate of its own, `family-` with its name, that
fills in the trait `Brand`: its packets, its gate, how its answers are read, and its model files.
The rest is here, so a next brand doesn't write it again.
[`adding-a-brand.md`](adding-a-brand.md) says how to add one.

## What a brand says

| In `Brand` | What |
|---|---|
| `questions` | what can be asked, with the packet. The first one is the firmware |
| `is_needed` | which of those a session needs before it may change anything. Razer needs none, NZXT what is connected |
| `read`, `firmware` | what an answer means, and which one is the firmware |
| `is_no_answer_yet`, `is_busy`, `may_end_in` | which "no" leads to another read, which to another question, and which may be passed over |
| `paint` | the packets that give the named parts their color |
| `connected` | which parts have something connected now. Without an answer nobody knows, and every part gets its packets |
| `PACE`, `PATIENCE` | the wait after a packet and for one transfer, and how long an answer may stay away. After how long a device counts as hanging follows from `PACE`, see [`devices.md`](devices.md#when-a-device-counts-as-hanging) |
| `busy_is_taken` | whether `busy` after a color means that the device took it. So it is for Razer. Without it such a color ends the session, and it is never told as shown |
| `private` | the bytes of an answer that nobody may see, such as the number of a chip. It gets the bytes that came in and not the question, as they can belong to another one |
| `gate` | its gate. It needs a `Key`, and only this crate can make one |
| `FILES`, `MAY_BE_SENT_COLORS` | its models, and the devices that may get colors |

## Models

- `Models::built_in` has the models of a brand, and `Models::made_up` takes others for a test. Those
  can only have product numbers from `ff00` to `ffff`, so they never fit a real device.
- `Models::checks` is the only place that puts a gate together with a model. So nobody can hand a
  gate a model of their own for a device that exists.
- `MAY_BE_SENT_COLORS` has every device that may be sent colors, or anything else that changes it,
  with the firmware. A model is left out only when all its groups only read. The list is compared
  each time a program reads the models. A model file that gives colors to another device or
  firmware stops all of them until that list is changed too, so a build that ran no test keeps to
  it as well.
- A device without a file has no checks at all, so it isn't even asked anything.

## A session

`Session` is one conversation over one port.

1. `open` opens the device and sends nothing.
2. `firmware` is the first question, whatever is asked first. A device that doesn't answer it is
   asked nothing more.
3. `begin` asks the firmware and what the brand needs. A wrong answer to one of those ends the
   session.
4. `unlock` uses the firmware that this session heard. Nobody can give it another one: only
   `session.rs` can make a `Firmware`, and no port of a brand opens for changes without it. When
   something that the brand needs isn't known, the session stays one that only reads.
5. `information` asks the rest of the list, each question once.
6. `show` gives each named part one color with a brightness, or off. A part with nothing connected
   gets no packet. What happens to a part that isn't named depends on the brand: a Razer device
   gets whole frames, so it goes dark. An NZXT channel keeps what it has. `devices` names
   every part, except in a lighting controller: there it names only the channels that were set.
7. `look` sends nothing. It says whether the device is still there and who else has it.
8. Dropping the session lets the device go.

[`devices.md`](devices.md) says what `commander-devices` makes of a session, and what a model
without a file would need.

- When an answer isn't there yet, it is read again and nothing is sent for that. A feature report is
  read again after the pause of `PACE`. An input report is read at once, as the next one waits in
  line. A quick device is read once, so a moving color loses no time.
- `PATIENCE` counts from the first read, and the last read comes after it. The first read comes
  after the pause, so the time that the look at the running programs takes doesn't count. An answer
  that isn't there by then is no wrong answer: the device counts as silent and is tried again later.
- A read of an input report can take as long as `within` of `PACE`. So a packet with its answer can
  take four times that and `PATIENCE`: the packet, the first read, the read that goes on past the
  limit, and the last one. The device doesn't count as hanging in that time, as each transfer that
  ends is a sign of life.
- A stop ends a wait at once. `Tell` hears of a packet once, with the last answer that was read.
- After a wrong answer or a failure the session is over, for colors too. Whoever wants to go on
  opens a new one. A program of the maker that runs doesn't end it: that is asked again at the next
  step. Only when that program started halfway a color, the session is over too.
- That program can also start after the look and before the answer. Its packet then takes the
  place of ours. So when the answer is still not there at the limit, the session looks once more who
  has the device. A program that is found is named, in place of the wrong answer.
- A stop can cut a color. The packet that shows it then stays out, and the session is over. The gate
  doesn't check the order, as it sees one packet at a time. Outside this crate nobody can get a port
  that takes a single one.
- `Tell` hears of every packet that was given to the system, with its time, once its transfer has
  ended. `went_out` is false when the system refused it at once. The next packet goes out only
  after `Tell` has returned. A packet that a stop or a program kept back isn't told. Before the
  first packet of a color `Tell` gets `MayChange`.
- Only an answer that is good is told as a whole. Of any other one `Tell` gets the first nine bytes.
  The bytes that `private` names are zero in both, and `Exchange` says which ones those are.
- `try_out` is for a model nobody tried. Only the tester may call it, see
  [`tester.md`](tester.md).
