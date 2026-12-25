# bridge

- `Serve`: waits for `readDone` before `wg.Wait`, because the reader's goroutine is the only one that calls `wg.Add`.
- `writer.send` refuses a line longer than `MaxLine`, because the other side ends the connection when it reads one, and the window closes with it. `Serve` answers such a call with an error instead and leaves out an event that is too long, so who sends an event keeps it short enough and logs it when it isn't (`control`, `maxStateEvent`).
