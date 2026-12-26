# keys

- A held key repeats its down event on Windows. On Linux `readNode` drops the
  repeats. A user of `Listen` must handle both.
- `handle` reads into 64-bit words because the header that Windows writes must
  be aligned to 8 bytes.
- `LockHeld` asks for the three lock keys only and keeps nothing. While the
  window in front belongs to a program with higher rights, Windows doesn't tell,
  and it reports false.

## A key that stays down

`Held` writes a line to the log when a Windows, Ctrl, Alt, or Shift key stays
down unusually long, to find the cause of a key that got stuck. Only the eight
keys in `heldKeys` may ever be in it. `Key` drops every other key before it
stores anything, and `TestHeldKeepsNothingOfOtherKeys` checks that.

- What Windows says decides whether a key is down (`Look`, once a second). What
  the KB7 reported (`Key`) only explains it:
  - A press and no release since: the key is still down, or the KB7 never sent
    the release.
  - A release, while Windows still says down: the release got lost in Windows, or
    something else holds the key. That can be a button of Commander that is held,
    another program, or another keyboard.
  - On a keyboard layout with AltGr, Windows also says left Ctrl is down while
    AltGr is. The KB7 doesn't report that one.
- `longWindows` is 10 s: arranging windows with the arrow keys takes less.
  `longOther` is 2 minutes, because games use Shift, Ctrl, and Alt to run, crouch,
  and look around. `longShortcut` is 2 s, for a Windows key that was down when
  Windows was locked.
- A new press reported by the KB7 starts the count again, so a key that is tapped
  at every look doesn't count as held. Another keyboard has no such reports.
- Windows also says "up" on the lock screen and while the window in front belongs
  to a program with higher rights. The line about the release can therefore come
  too early.
- `upFor`: the notice that Windows is locked comes after the key already looks
  released. So the end of a hold waits 3 s, and `Locked` can still see it. The time
  in the line is the time until the first look that found the key up.
- `Locked` forgets what the KB7 reported, because a release on the lock screen
  doesn't reach Commander.
- After more than `upFor` without a look, for example because the PC slept, the
  count starts again without a line.
- `deliver` calls `seen` before it writes to the channel. The channel drops events
  when it is full, and `Held` must not miss a release.
- `SystemHeld` gives nil outside Windows, and a nil `Held` does nothing.
