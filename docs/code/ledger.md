# ledger

- Versions before a change of the file must still read it. They skip `named`,
  which is left out while it is empty, and a slot that has a hash and no users.
- A slot without a state isn't an empty slot: what it holds isn't known.
