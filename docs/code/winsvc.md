# winsvc

- `State.Pending` of a program, such as RGB Fusion, means that its window is open. For a service it means that the service is starting, stopping, pausing or continuing.
- `handle.startType` reads into 8-byte words, because Windows needs the buffer aligned. With a byte buffer the program crashes when the buffer happens to be somewhere else, so a test can pass and the crash still come.
