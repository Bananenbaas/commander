# answer

What a report shows and hides is in
[`../design/device-test.md`](../design/device-test.md).

- A `Rule` belongs to one question. `Check` proves that the answer is ours,
  `Known` names the bytes whose meaning is known, `Texts` the fields with text
  and the form that text must have, `Secret` and `Hides` the bytes shown as `xx`.
  A byte that isn't named is only counted.
- `Answer.Bytes` has zeros in the place of every byte that isn't known, so a line
  made from it can't tell more than the report shows. Printing an `Answer` gives
  the text for the report, with any verb.
- A run of unknown bytes that are all `00` or all `ff` is shown as such, because
  that says nothing about anybody.
- `Feature` compares the report number and the count of bytes Windows gives.
  Windows doesn't count the first byte of a report without a number.
- `Apart` is for a part of something larger, such as a name or a sector. The part
  isn't shown; the whole gets its own rule.
- `LooksLikeText` finds four different letters or digits in a row. A field with
  numbers refuses such an answer. Where two fields meet, only those bytes are left
  out.
- `answertest` has the recognizable text of the tests and looks for it as text, as
  hexadecimal and as decimal numbers.
