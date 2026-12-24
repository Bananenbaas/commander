# defaults

- `defaults.toml` being there means that the snapshot is complete. So `write`
  writes it last, `Replace` moves it away first and `putBack` puts it back last.
- `put` sets the file mode because `os.CreateTemp` makes a file that only its
  owner can read, unlike the other files of the folder.
- `screen15` in the tests is report `0x0d` as read in capture
  `59-swarm-screen-timeout-1`.
