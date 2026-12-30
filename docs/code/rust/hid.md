# hid

The checks before a write. The part that opens a device isn't there yet.

## From a packet to a cleared packet

`Packet` is only bytes and a kind. Anyone can make one, with anything in it.
`Cleared` is a packet that may be sent. Its fields are private and it has no
constructor, so the only way to one is through the three checks of `Checks`:

1. **The maker's list**, `commands.rs`: the commands that are open for a USB
   vendor, each marked as a question or a change. A vendor without a list has
   nothing open. For the two changes of Razer the list also holds the first
   arguments, so a gate with a mistake still can't store anything in a device or
   start another effect.
2. **The family's gate**: the exact packets. It says which group a packet belongs
   to and which cells light up. A gate that calls a change a group that only
   reads isn't believed.
3. **The model's rights**: whether the model has that group on this firmware, and
   whether every lit cell is in one of its zones.

`Refused` says which check said no.

## Two kinds of checks

- `Checks::new` always gives `Checks<_, ReadOnly>`. It has no `change`.
- `unlock` takes the firmware that the device answered. It gives
  `Checks<_, ReadWrite>` only when the model may change something on it.
- `question` refuses a change, also on a device that may be changed. So a change
  can't slip through where only a question is expected.

## For the part that sends

- It takes `Packet` and keeps `Checks` to itself, so a cleared packet never waits
  outside of it. Until then `Cleared::usb` says for which device it was cleared,
  and it can't be cloned.
- The firmware for `unlock` must come from an answer of that same connection.
  Nothing here can check that.
- `Gate::look` has no memory. A family that needs an order needs one that
  remembers what was sent, not what was checked: the third check can still say
  no after the gate said yes.
