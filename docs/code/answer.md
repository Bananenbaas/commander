# answer

What a report shows and hides is in
[`../design/device-test.md`](../design/device-test.md).

- A `Rule` belongs to one question. `Check` proves that the answer is ours,
  `Known` names the bytes whose meaning is known, `Texts` the fields with text
  and the form that text must have, `Secret` and `Hides` the bytes shown as `xx`.
  A byte that isn't named is only counted.
- `Answer.Bytes` has zeros in the place of every byte that isn't known. A known
  byte that is left out because it looks like text keeps its value there, because
  the way back needs it. `Answer.Shown` has a zero for that one too. Printing an
  `Answer` gives the text for the report, with any verb.
- A line made from `Answer.Bytes` could tell more than the report shows. The device
  test makes each line from both (`Read.facts`) and leaves out a line that
  differs. The packet with an old setting is shown with `Numbers`, which leaves out
  what looks like text in the same way.
- A run of unknown bytes that are all `00` or all `ff` is shown as such, because
  that says nothing about anybody.
- `Feature` compares the report number and the count of bytes Windows gives.
  Windows doesn't count the first byte of a report without a number.
- `Apart` is for a part of something larger, such as a name or a sector. The part
  isn't shown; the whole gets its own rule.
- `LooksLikeText` finds four different letters or digits in a row. A field with
  numbers refuses such an answer. Where two fields meet, only those bytes are left
  out. Give each value its own span if the answer has to count anyway: the
  settings of an ASRock board, and the colors and DPI steps of a profile.
- `answertest` has the recognizable text of the tests and looks for it as text, as
  hexadecimal and as decimal numbers.
