# keyboard

The measured times and orders are in [`../PROTOCOL.md`](../PROTOCOL.md).

- `KB` isn't safe for concurrent use.
- No frame or report is sent a second time after an error: whether the keyboard
  took the first one isn't known.
- `WriteTypes` returns before the keyboard has taken the table over. The caller
  waits with `WaitRedraw`, and switches no profile when that fails.
- `FactoryReset` sends the report and nothing else. The wait and the read after
  it are the caller's (`apply.FactoryReset`).
- `SendFrame`: the keyboard doesn't answer an `a3` frame. In every capture the
  frame that was read after one is the acknowledgement of the next lighting
  bank. So it reads nothing, and it is called between two lighting sets, never
  inside one.
- `lightAckTimeout` is how long `StreamLights` waits for each answer (100 ms).
  Commander's loop stands still meanwhile, so a press on the keyboard waits too. The
  measurement is in `../PROTOCOL.md` ("Lock LED reports during a lighting stream stop
  the keyboard answering"). It is `device.LightingDeadline`, because the history has to
  call the same answers late.
- An answer has the number of its bank and nothing of its set, so one that comes late
  could count for the same bank of a later set. After a missed answer, ask `LightsReady`
  before the next set: it says no until every missed answer has come, or until 0.4 s
  after the last bank that missed one was written. It doesn't wait itself, so the loop
  goes on with presses. The cost is lighting that stands still for as long as the answer
  is late, and for 0.4 s when it never comes, as nearly all missed ones do. An answer that
  is later than that can still count wrongly; the latest one seen in use came after 0.31 s,
  and the longest pause in a capture, with a lock key held, was 0.9 s.
- `StreamLights` sends the set also when `LightsReady` says no, for the last set before a
  stop, which can't wait that long.
- `LightsSilentFor` measures how long the KB7 has gone without answering a lighting
  command. A late answer from an earlier bank ends the silence if the KB7 still
  owes that answer. The wait for the current bank continues.
- A missed answer is a timeout, and `run` never opens the keyboard again for it.
- `screen0d` in the tests is report `0x0d` as read in capture
  `59-swarm-screen-timeout-1`.
