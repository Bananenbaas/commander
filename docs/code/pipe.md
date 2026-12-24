# pipe

- `NewName`: the random part keeps another account from taking the name before Commander listens on it.
- `Listen`: sets the pipe's owner to the user. In an elevated process the default owner is Administrators, and `Dial` would then refuse Commander's own pipe.
- `Listener.pending`: Windows writes to an `Overlapped` until its call is complete, so each one is on the heap and stays in this map until then. `connect` returns only after the call completed, or was canceled and waited for.
