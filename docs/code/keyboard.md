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
- `screen0d` in the tests is report `0x0d` as read in capture
  `59-swarm-screen-timeout-1`.
