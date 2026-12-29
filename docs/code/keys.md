# keys

- A held key repeats its down event on Windows. On Linux `readNode` drops the
  repeats. A user of `Listen` must handle both.
- `handle` reads into 64-bit words because the header that Windows writes must
  be aligned to 8 bytes.
- `LockHeld` asks for the three lock keys only and keeps nothing. While the
  window in front belongs to a program with higher rights, Windows doesn't tell,
  and it reports false.

## A key that stays down

`Held` writes a line to the log when a Windows, Ctrl, Alt, or Shift key, or one of
F13 to F24, stays down unusually long, to find the cause of a key that got stuck.
Only the keys in `heldKeys` may ever be in it. `Key` drops every other key before it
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
- F13 to F24 are often push to talk on a mouse or a small keypad. `longFunction` is a
  minute. When every device that pressed the key reported its release and Windows
  still says down after `upFor`, the line comes at once. It names the device of the
  last press, not the KB7, and doesn't ask for the KB7's history. No line while a
  program acts as if the key is still down means that Windows saw the release.
- A new KB7 press restarts the count. For each of these keys, `Held` also
  remembers the last press from any source. A repeat from the same device counts
  once until it reports a release or Windows says the key is up. A zero device handle means a program. Only the
  USB vendor and product numbers identify another keyboard in the log.
- `Look` skips the key check while the program in front has a higher integrity
  level than Commander or denies access to its process or token. The count
  continues. The log mentions this if it happened during the hold or in the
  minute before it began. It keeps no window title or program name.
- `upFor`: the notice that Windows is locked comes after the key already looks
  released. So the end of a hold waits 3 s, and `Locked` can still see it. The time
  in the line is the time until the first look that found the key up.
- `Locked` forgets reports from all sources, because a release on the lock screen
  doesn't reach Commander.
- After more than `upFor` without a look, for example because the PC slept, the
  count starts again without a line.
- `deliver` sends only KB7 events to the channel. It calls `seen` first so a
  full channel can't hide a release. On Windows, `seen` also gets the eight
  keys from other keyboards and programs.
- `SystemHeld` gives nil outside Windows, and a nil `Held` does nothing.
