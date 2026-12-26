# ledger

- Versions before a change of the file must still read it. They skip `named`
  and `lit`, which are left out while they are empty, and a slot that has a hash and no users.
- A slot without a state isn't an empty slot: what it holds isn't known.
