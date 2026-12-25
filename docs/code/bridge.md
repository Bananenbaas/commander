# bridge

- `Serve`: waits for `readDone` before `wg.Wait`, because the reader's goroutine is the only one that calls `wg.Add`.
- `writer.send` refuses a line longer than `MaxLine`, because the other side ends the connection when it reads one, and the window closes with it. `Serve` answers such a call with an error instead. An event that is too long still ends the connection.
