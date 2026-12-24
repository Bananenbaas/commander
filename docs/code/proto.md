# proto

The frames are described in [`../PROTOCOL.md`](../PROTOCOL.md).

- `TypeApp` isn't the type of an application button alone: a modifier on its own
  and a macro have it too. In the type table the value tells them apart
  (`AppType`). A touch report has no value, so a `Touch` of this kind can come
  from any of the three.
- `Table0d` has no checksum: the reports that were seen end in zeros, and their
  sums match nothing. Don't add one.

## Where the bytes in the tests come from

| Test data | Capture |
|---|---|
| `capture45` | `45-mixer-new-app-1` |
| `rename1`, `rename2` | `43-rename-profile-1`, `43-rename-profile-2` |
| `screenRead`, `screenSet30` | `59-swarm-screen-timeout-1` |
| `blueBlock` | made to be like those in `46-light-save-static-blue-1` |
| the 14,006 frames of `TestBackgroundFrames` | `06-screen-background-quadrants-1` |
