# runlock

- `AcquireNamed`: the same lock under another file name. [`ownfiles`](ownfiles.md) keeps two updates in one folder apart with it.
- `AcquireNamed` on Windows: opens a link itself. Windows would otherwise open its target, and delete that when the lock is let go.
- `AcquireUserAs`: the user lock under another name, for a test version that runs beside Commander, see [`guestdevices`](guestdevices.md#it-leaves-the-pc-alone).
- `Acquire` on Linux: the release removes the lock file while it still holds the lock. After the unlock, the file could be that of the next holder.
- `mapCreateError`: access denied doesn't mean that the lock is held. Windows also gives it for a folder that can't be written to and for a lock file that is still being deleted.
