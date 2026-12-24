# keys

- A held key repeats its down event on Windows. On Linux `readNode` drops the
  repeats. A user of `Listen` must handle both.
- `handle` reads into 64-bit words because the header that Windows writes must
  be aligned to 8 bytes.
- `LockHeld` asks for the three lock keys only and keeps nothing. While the
  window in front belongs to a program with higher rights, Windows doesn't tell,
  and it reports false.
