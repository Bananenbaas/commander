# request

## Taking a request

- `removeRetry` tries five times because on Windows another program may have the request file open for a moment.

## Tests

- `TestSendTaken` polls `Take`, as the loop does. A single `Take` can run before `Send` has written the file, and then nobody takes the request.
