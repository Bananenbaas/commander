# hid

The one place that opens, reads and writes devices, and the checks before a write.

## From a packet to a cleared packet

`Packet` is only bytes and a kind. Anyone can make one, with anything in it.
`Cleared` is a packet that may be sent. Its fields are private and it has no
constructor, so the only way to one is through the three checks of `Checks`:

1. **The maker's rule**, a file per maker in `makers/`. `Rule::finish` says which packets are open
   for a USB vendor, and whether each is a question or a change. A vendor without a rule has
   nothing open. It stands here and not with the brand, so a mistake in a gate is never the only
   lock. There are two kinds of rule:
   - `Forms` is a fixed table, for Razer and NZXT. A maker can have several forms of packets, each
     with its kind and its length. The bytes go out as the brand made them. For the two changes of
     Razer the table also holds the first arguments, so a gate with a mistake still can't store
     anything in a device or start another effect.
   - The rule of Logitech completes a packet. The brand makes it with `Packet::named`, with the name
     of a feature and without the bytes that depend on the device. See
     [`logitech.md`](logitech.md). `Forms` refuses a packet with a name.

   What the rule gives back is what the gate looks at, and what goes out.
2. **The family's gate**: the exact packets. It says which group a packet belongs
   to and which cells light up. A gate that calls a change a group that only
   reads isn't believed.
3. **The model's rights**: whether the model has that group on this firmware, and
   whether every lit cell is in one of its zones.

`Refused` says which check said no.

A rule may have a memory, and `port.rs` keeps it up to date without knowing what is in it. Every
report that is read goes to `Rule::came_in`, with the packet it was read for. A report that was
already waiting before a question comes without one, as it can't be the answer. Such a report can
change what the rule allows, so the packet goes through the three checks once more before it goes
out. `Rule::forget` is called at an opening, at each `look`, and after each error. `Checks` keeps
the rule in a `RefCell`, so that `question` and `change` need no `&mut`.

## Two kinds of checks

- `Checks::new` always gives `Checks<_, ReadOnly>`. It has no `change`.
- `unlock` takes the firmware that the device answered. It gives
  `Checks<_, ReadWrite>` only when the model may change something on it.
- The compiler ties a gate to its family. A family names its one gate with
  `Guarded`, and Rust lets only the crate of the family write that. `Checks::new`
  takes no other gate for that family.
- The compiler doesn't hold back somebody who writes Rust in this repository. A new
  family with the vendor of Razer and a gate that says yes to everything compiles.
  What holds is that somebody reads each change, and the checks in
  [`standards.md`](standards.md).
- `question` refuses a change, also on a device that may be changed. So a change
  can't slip through where only a question is expected.

## Which devices are opened to describe them

`Devices::list` takes the USB numbers that are wanted, the ones in the model files. It opens
nothing else, not even to describe it, and leaves it out: the program makes this list at each USB
change, and the other devices on the PC belong to other programs. A wanted number of a vendor
without a rule isn't opened either. The numbers come from the path. A lease lists only its own
number. `everything_of_this_computer` opens them all, and is only for the comparison at the end of
this page.

## From a device to a port

1. `Devices::of_this_computer` takes the name `Local\Commander-Devices` and gives
   the devices. `OtherCopy` means that another program has them. It doesn't wait
   or try again; that is for the caller, who can stop waiting. The name stays
   until the process ends, whatever thread took it.
2. `lease` gives a device to one owner. A second one gets `Taken`.
3. `Lease::open` looks up the collection that the model describes and gives a
   `Port` that only reads. It asks the opened handle again who it is and what
   reports it has, as the device can change between the list and the opening.
   Only what the handle itself says counts for the port. `Port::unlock` works as
   in `Checks`.
4. `ask`, `send` and `series` take a `Packet` and check it themselves, so a
   cleared packet never waits outside of a port.

A lease is for a `Spot`. For a device with a USB number of its own that is the number, and a
`UsbId` turns into one by itself. For a device behind a receiver it is the number, the `body` of
the receiver, and the slot, and `Spot::behind` makes it:

- Two receivers with the same number are two spots. Each opens only its own receiver.
- A receiver whose `body` the system can't tell gets no spot, so it is left out.
- A collection with the same number and an unknown `body` may be of this receiver, and may be its
  lamps. Then the receiver isn't opened, and `open` says `TwoAlike`.
- The maker's rule gets the slot. `Forms` has nothing open for one, and Logitech only for slot 1.

One receiver has one lease, whatever its spot. While a slot of it is taken, its other slots and the
number alone are too. The number alone takes every receiver with that number. Two leases would be
two open handles, and each would hear the answers to the other. If two slots of one receiver ever
have to work at the same time, they need one handle that they share, and that isn't there.

`hid` doesn't know which numbers are receivers. No program makes a spot behind a receiver yet. For
`devices` every spot is a number, so nothing changes there.

Two devices with the same number and without a slot are refused, and `TwoAlike`
says so. `Listed::body` tells which collections belong to one device, so it doesn't matter
what the collections of the second one look like (`is_there_twice` in `find.rs`). When the
system can't say it for one of several collections, that counts as two. One device with two
control collections has another shape than its model.

`Connection` is one device at one place: its `body`, and the path of the control collection,
or of the first one when none fits the model.
`Lease::only` makes a lease that opens no other one. If only another device with that
USB number is there, `open` says `NotConnected`, also when it has the same path. The path alone
counts only when the system can't say the `body` of one of the two. A collection without report numbers is taken only when the
model says `numbered = false`, and one with numbers only when it says `true`.

A lease has one port at a time. `open` gives `AlreadyOpen` until the earlier port
is closed, so two conversations with one device can't mix. A close that takes long
keeps the others waiting, and a handle that can't be closed keeps the lease shut
for good.

The lease comes back when it is dropped and the handle under it is closed. A
handle that can't be closed keeps the device, and the name with it, until the
process ends. For a slot that is the whole receiver.

The name counts for one signed-in user. Two people signed in to one PC can each
run a program with the same devices. That is known and stays so.

- The firmware for `Port::unlock` must come from an answer of that same
  connection. `hid` can't check that, as each family reads it in its own way. It
  asks for the `Firmware` type of the gate instead of a text. A family gives that
  type a private field, so only the code that reads the answer can make one.
  `Checks::unlock` takes any text, but such checks can't be put into a port.
- `Gate::look` has no memory. A family that needs an order needs one that
  remembers what was sent, not what was checked: the third check can still say
  no after the gate said yes.
- Whoever starts a series says whether a stop may cut it. Nothing checks that a
  change that the device stores is sent `ToTheEnd`.

## Who else has the device

A port looks right before each question and each change, also in a series that may
stop, and `open` looks before it opens anything. A family can't leave that out.
`InUse` says what it found:

- **The maker's program**, from the file of the maker in `makers/`. A model names it with a word,
  such as `razer-synapse`. A word without a program there opens nothing. For Razer that is
  `razersynapse`, `razersynapse3`, `rzsynapse` and `razerappengine`. Razer's two
  services alone don't count.
- **Dynamic Lighting in Windows**, for a device that has a collection for it
  (usage page `0059`). What is set for the device goes before what is set for all.
  "Not set" for both counts as on, with a name of its own.
- A list or a setting that can't be read counts as in use. So does a device with a
  collection that can't be read, as that one could be for Dynamic Lighting. The
  collections are listed again at each `open`.

Two ways to look send nothing. `Port::look` says whether the opened device is still
there and free. It asks Windows to describe the handle, as at the opening. That Windows
gives an error then for a device that was unplugged is expected and not measured.
`Lease::still_in_use` looks again after an `open` that found the device in use, without
a new list of all devices. It says nothing when the lamps of the device couldn't be read.

`Lease::without` adds programs to that list, for this lease. The tester gives it
every program for lights that it knows.

Two programs that don't know each other can always start in the same moment. The look
comes right before each packet, and can't rule that out.

A series that may stop looks at its start and again before every packet, the first
one too, as the caller may wait in between. A series `ToTheEnd` is looked at once,
before it starts, as it has to go on to its end. The answer to a question is read without another look, so a question that
went out isn't left unanswered in the device.

**All devices share the looks at the running programs** (`looks.rs`), one after the other. Windows
takes 4 ms to name 325 running programs, and many threads that ask at once don't get it sooner. So a
device that asks while a look goes on waits for the next one, and everybody who waits gets the answer
of that one. A look that had begun before a device asked never counts for it, so the answer is
as new as with a look of its own, and nothing is kept for later. A device waits for two looks at
most. With many devices one thread does nothing but look: a hundred that all change four times a
second keep one core of the processor at work. An answer that may be a little old would cost less.
But that is time in which Commander could write beside the program of a maker, so it isn't there.

What isn't shared is the comparison with the names of the maker, a quarter of a millisecond in a
release build, and the setting of Dynamic Lighting. What Windows takes to read that setting was never
measured.

On Windows this reads the names of the running programs and the value
`AmbientLightingEnabled`, in `Software\Microsoft\Lighting` of the user and in the
key of the device under it. Nothing is written.

`take_not_set_as_off` is for the tester, after somebody looked in Windows
Settings. It holds for that one lease. A PC without the page for Dynamic Lighting
would otherwise never get past "not set".

## A transfer that doesn't end

`transfer.rs` has the rule, the same for every operating system:

| Transfer | At its deadline | At a stop |
|---|---|---|
| Input report | canceled | canceled |
| Output report | canceled | goes on |
| Output report in a series `ToTheEnd` | goes on | goes on |
| Feature report, out or in | goes on | goes on |

After a cancel the thread waits until the system says that the transfer has
ended, however long that takes. So a device's thread can hang, and its lease
stays taken. The one who watches the threads has to see that and say so. A
report that went through at the last moment counts as sent.

`Lease::tells_of_each_end` takes a function that hears of each step that has ended, also of one
that failed. A step is a transfer, a look at who has the device, the list at an opening, or the opening
itself. While a step hangs it hears nothing, so that is how `devices` sees a hang.

Windows can also refuse the wait itself. Then the thread looks every 10 ms whether
the transfer has ended, and the table stays the same. The transfer, the handle and
the lease are kept. The thread itself can't say anything while it is in there, so
`Stop::cant_wait` has the reason for whoever holds the same `Stop`. The tester
writes it in its report.

Whoever waits can also give up, with `Stop::give_up`. The transfer still goes on
until the system ends it, but what comes then is `TooLate`, and nothing more goes
out. That can't be taken back. A series `ToTheEnd` doesn't look at it.

The last look at a stop and at giving up comes right before `Handle::start`, and no
lock is held during that start. So `stop` and `give_up` never wait for a device, also
not when a driver keeps a start waiting. The price is one packet: one that got past
that look counts as on its way, and can still start when `stop` has returned. Nothing
comes after it. A series `ToTheEnd` doesn't look.

`handed` of a port tells about its last packet. `at` is the time at which it was
given to the system. It is empty when a check, a program or a stop kept that packet
back. `went_out` is false when the system refused the packet at once. So a report
can tell the three apart.

A question in an output report is answered by the first input report after it.
Input reports from before the question are thrown away first, after the maker's rule has seen them. If more than 64 of
them come, the question isn't sent, as an old one could pass for its answer.

`hear_again` reads the answer to the last packet once more: a feature report after the pause of the
port, an input report at once, as the next one waits in line already.
It sends nothing and doesn't look who has the device, as the packet is out already. The
family decides which answer is too early and when to give up.

## The border

`border.rs` says what an operating system must do: list the collections and the device
each one belongs to, open
one, say what an open one is, start a transfer, wait for it, cancel it, close, hold a name, name the
running programs, and read the setting of Dynamic Lighting. The rest
of the crate knows nothing of Windows. `win/` is the side for Windows and
`sim` a pretend one for tests. `border` is public because `sim` is another
crate. Only `hid` and `sim` may use it, and `standards` checks that. The handle of
a real device can't be reached through it either.

`sim` gives a feature report only for the number that was asked, never more bytes
than there is room for, and only as many as came. An answer that a test makes up
may use the pretend device itself, or stop the line that asked: it is made up during
the wait, not at the start of the transfer. Another feature
report during that time finds the device busy, so answers keep the order of their
questions.

The unsafe code is in `win/` only:

- Every transfer runs in the background. Its memory is freed in one function, and
  only when Windows gives the end of the transfer. The end, the error and the
  count come from one call. The state in the memory itself is never read, as
  Windows may be writing it. `next` in `file.rs` has the decision, without a call
  to Windows.
- `hid.dll` and `cfgmgr32.dll` are loaded while the program runs, by their full
  path in the folder of Windows. By name alone, Windows gives a DLL of that name
  that is loaded already, wherever it came from. The other functions are in
  `kernel32.dll` and `advapi32.dll`, which Windows never takes from another
  folder.
- A collection that Windows keeps to itself is opened without the right to read or
  write. Feature reports still work then, as in the Go code.
- `body.rs` asks Windows for the tree above a collection. The device is the highest one in it
  with the same USB numbers. Above that comes the hub. Without USB numbers, as with
  Bluetooth, it is what the collection hangs on. Nothing is opened for it.
- No serial number or other text is asked of a device. Windows itself has the serial number in
  some paths and in the name of a device, so they print as `<path>` and `<device>`.

## The last words of the program

A panic in the thread of a device costs only that device. A bad pointer, a full stack or a second panic
during the first one ends the whole program. `last_words.rs` lets the thread that did it say what it
was working on, in one line on stderr:

```
fault c0000005 1532:ff02
```

- The first number is the exit code of the program, the second one the USB number of the device. The number of a
  unit isn't in it, as the next program gives other ones. Commander believes the line only when that is the exit
  code it sees, see [`guest.md`](../guest.md#who-ended-the-program).
- `works_on` sets it for as long as some work takes: `devices` for the whole thread of a device, and
  `list.rs` for each path that it describes. The look at the running
  programs is for all devices, so it is done for nobody (`looks.rs`). Wrap new work for one device in
  it too, when it runs in another thread.
- `says_what_it_worked_on` comes first in `main`. For a bad pointer and a full stack it sets the function
  that Windows calls last, when nothing else handled the fault. The panic hook does it for a second panic. The
  line goes out with one call to Windows, without a lock and without memory from the heap, as either can be
  broken by then. It starts with a line end, because another thread can be in the middle of a line.
- **The line waits for whoever reads stderr.** When that pipe is full and nobody reads it, the program doesn't end
  until somebody reads it, closes it, or ends the program. Commander always reads it.
- It also tells Windows to show no error message and to make no report. That is for the tests, which end a program
  on purpose: one that Commander starts has that setting already.
- **Nobody is named** for an abort, for memory that Windows refuses, and when Windows itself finds the heap
  broken. The program ends then without a call to any of its functions.
- **The wrong one can be named** when the unsafe code here, a driver or Windows writes over the memory of
  another thread. Then that thread has the fault. In a test that did this on purpose the wrong thread was
  named in 121 of 200 runs.

## What Linux needs

On Linux everything answers `NotSupported`. A side for it has to:

- give the lengths as Windows does, with one byte for the report number, also when
  the reports have none, and one entry for each usage at the top of a descriptor;
- give each collection its `body`, a text that is the same for all collections of one device at
  one port and for nothing else, such as the folder of the USB device in `/sys`. Without it
  every device with two collections counts as two;
- put a name in place of `Local\Commander-Devices` that goes away with the
  process;
- run a feature report in a thread of its own, as `hidraw` has no way to cancel it
  and `start` may not wait;
- wake a waiting read at a stop;
- say what a thread worked on when the program goes down. `works_on` only does the work there;
- name the running programs. Until then every port says that it can't know who has
  the device, and sends nothing.

## What nobody has measured

- Nothing here has touched a real device. The tests use named pipes and `sim`, and
  a pipe takes no feature report.
- Windows is said to leave the report number out of its count when the reports
  have none. `What::moved` adds one for it. If that is wrong, an answer that is
  one byte short looks complete.
- The tree that Windows has above the collections of a real device was never read by this
  code. `body.rs` has made-up ones, and the tests ask Windows only for the top of the tree. If
  it is wrong, a device with more than one collection is refused as `TwoAlike`.
- The setting of Dynamic Lighting was never read by this code. The list of programs was, by hand and
  only to see how long it takes. The tests give it made-up ones, so that no test reads what runs on a
  computer.
- Whether a feature report can be canceled. Nothing depends on it.
- Whether the driver of a device ever keeps the start of a feature report waiting.
  Then only the thread of that device hangs.
- Whether the list of collections equals that of Go. To see that, with Commander
  closed:
  1. In the root, run `cargo run --example list -p hid > rust.txt`.
  2. Copy `crates/hid/fixtures/print_list_test.go` to `screen/internal/device/`,
     set `HID_LIST` to the full path of `go.txt`, and in `screen/` run
     `go test -count=1 -run TestPrintTheListOfCollections ./internal/device`.
     Remove the copy.
  3. Compare the two files.

  Both only list. Nothing is sent to a device.
- The delay of a key press from Rust to Go. That needs the program that sends it.
