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
- An answer has the number of its bank and nothing of its set. After a missed
  answer, `StreamLights` drops what comes late: at the end of that set, and before each
  set in the second after it (`lateUntil`). Without that, an answer that comes between
  two sets counts for the same bank of the next set. One that comes while that bank
  waits still counts, and then the bank's own answer is dropped at the next bank.
- A missed answer is a timeout, and `run` never opens the keyboard again for it.
- `screen0d` in the tests is report `0x0d` as read in capture
  `59-swarm-screen-timeout-1`.
