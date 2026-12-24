# bridge

- `Serve`: waits for `readDone` before `wg.Wait`, because the reader's goroutine is the only one that calls `wg.Add`.
