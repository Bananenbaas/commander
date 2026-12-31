# runlock

- `AcquireNamed`: the same lock under another file name. [`ownfiles`](ownfiles.md) keeps two updates in one folder apart with it.
- `Acquire` on Linux: the release removes the lock file while it still holds the lock. After the unlock, the file could be that of the next holder.
- `mapCreateError`: access denied doesn't mean that the lock is held. Windows also gives it for a folder that can't be written to and for a lock file that is still being deleted.
