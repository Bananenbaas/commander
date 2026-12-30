# The window, redesigned: stage and dock

Status: approved on 2026-12-06, with the texts in "Texts". Steps 1 to 7
are built, see "As built". Since 2026-12-25 the Buttons page of the KB7 and
the DisplayPad isn't a stage and dock anymore, see "Step 5".

## Intent

The pages of the window grew by addition: each new option was put under the
last one. A page is now a long slab of options that do not hang together,
with one heading level, no fixed place for labels, and a different build of
the same subject on each device. Lighting is the worst of them, and its
Advanced view differs from its Simple view in layout, wording and controls.

The controls themselves (switches, segments, color swatches, sliders, the
cut-corner buttons, the pictures on the screen buttons) work well and stay.
What changes is the structure of a page, the type scale and the spacing.

## Goals

- A page reads as one whole: the device in view, the options beside each
  other, and only the settings of what is chosen.
- One skeleton for every device page, so a new device gets a page that
  looks like the others.
- The same thing looks and is named the same everywhere: in Simple view and
  Advanced, on the KB7 and on the G703.
- At the usual window size (about 1150 by 1060) a page does not scroll. A
  long list scrolls inside its own card.

## Non-goals

- No new functions. Every option the window has today stays, with the two
  removals named under "Advanced".
- No change to what is saved, to the calls between the window and
  Commander, or to any file.
- No new look for the controls. In particular: no pill-shaped buttons, and
  the pictures on the screen buttons keep Commander's style as it is.

## Anti-goals

- A tidier list. The first attempt kept one column of label and control
  rows under the device picture; it was still a slab and was rejected.
- A page where the device picture scrolls out of view while its options
  are being set.
- Options hidden so deep that a user cannot find what was visible before.

## Approaches

Sixteen comparable programs were looked at from public screenshots, help
pages and reviews (peripheral suites, lighting programs, programs for
buttons with screens, and three open-source ones). Three structures came
out of that:

1. **Stage and dock.** The device stays fixed at the top (the stage).
   Below it a row of cards (the dock): what there is, the choice for the
   one picked, and only the settings of that choice. A switch chooses the
   situation. It replaces "under each other" by "beside each other", and
   the dock's height is a hard limit on how much a page can show. Cost:
   not everything is visible at once any more.
2. **Workbench.** A narrow rail, the device on the left, one inspector of
   full height on the right. Familiar, but the inspector is again one
   column that grows into a list; a program with the same three lighting
   parts as Commander shows exactly that.
3. **Overview first.** A page of summary cards per device; a click opens
   one part. Calm, but every change costs a click more and the list only
   moves behind it.

Chosen: stage and dock, with the callout lines from the third for the
mouse (a line from each lamp to a one-line summary). Of the references it
is the structure of the one judged the most pleasant, and the only one
that removes the slab instead of moving it.

Two styles of it were drawn: Commander's present one (condensed capitals
everywhere) and a calmer one. Chosen: the calmer one, with Commander's own
button shapes.

## The skeleton of a device page

From top to bottom, always in this order:

1. **Head**: the device's name and its lead line; on the right the scope
   the page works on (the KB7's profiles) or the device's own action
   (Rename).
2. **Tabs**, in a fixed order: Buttons, Lighting, then the device's own
   (Mixer, Profile, Screen, Sensitivity), Advanced last (called Defaults
   until 2026-12-22). Advanced holds the defaults, the factory reset and the
   card of the vendor's Windows service, the same on every device; a device
   with none of these has no Advanced tab.
3. **Notice strip**, only when there is something to tell (the vendor's
   service while it runs, a device another program has in use). One strip, above the
   tools, never between options.
4. **Tools**: on the left the situation switch, on the right the view
   switch (Simple view, Advanced). Always in the same place.
5. **Stage**: the device. It does not scroll. What always applies sits in
   a strip along its lower edge (the KB7's Brightness).
6. **Dock**: cards beside each other, the only part that takes up the
   rest of the height. From left to right: what there is, the choice for
   the one selected, the settings of that choice.
7. **Save bar**, unchanged in what it does.

The stage takes the shape the device has. A wide device, such as the keyboard,
has the stage on top and the dock below.

A tab without a device picture (Mixer, Profile, Screen, Advanced, Sensitivity)
has no stage: it is cards in the same card language, two beside each other
where the content allows.

### The shell

The top bar goes. The helmet and the name stand at the top of the sidebar,
and the status ("Running · StarCitizen", the game profile alone while the
KB7 is not listed) at its foot. The sidebar's three groups and their
texts stay.

Help (2026-12-08): the Commander group ends with a row "Help", after
Updates. It is no page: a click opens the chooser of a new issue on GitHub
(`https://github.com/Bananenbaas/commander/issues/new/choose`) in the
browser and leaves the page shown as it is, and the row is never the
current one. It has no line under it and no tooltip. The tray menu has an
item "Help" after "Open log" that opens the same address. Both go through
Commander (the window's `openHelp` call, the tray's `openPath`), which
opens `control.HelpURL`, the one place the address is written in Go. A
help page of its own is planned for later; the row will then open that.

### Type, spacing, shapes

| | Value |
|---|---|
| Page title | 34 px, Barlow Condensed, not capitals |
| Card heading | 18 px, system face, semibold |
| Tabs, names of parts and effects | 15 px |
| Labels, controls, text | 14.5 px |
| Notes | 13 px, muted |
| Spacing steps | 4, 8, 12, 16, 28 px |
| Card | padding 20, gap 16, radius 10 |
| Page margin | 28 px |
| Tile and row | radius 8 |
| Field and small button | radius 6 |

Barlow Condensed in capitals stays where it is the mark of a control: the
cut-corner buttons for a commit (Save, Discard), the profile chips, the
key caps. Headings, labels and card titles are in ordinary letters.

Buttons have two ranks. The cut-corner button is for the actions that
commit. Everything that helps (Add color, Record key,
Rename) is the small button. An action that destroys (Remove lighting,
Delete, Remove of a layer or a status light) is a small red text at the edge
of its card, never a large button among the options.

Both themes keep working; the values above are sizes, not colors.

### Smaller windows

Below the height at which the dock would get under about 300 px, the page
scrolls as a whole, as now, so that nothing becomes unreachable. The
smallest window the pages are drawn for is 900 x 600, the smallest
Commander allows; the measurements are under "As built".

## The pages

### KB7, Lighting, Simple view

- Situation switch: "Commander running" and "Commander closed" (since
  2026-12-25; before, "In use" and "When Commander is not running").
- Stage: the keyboard, with the strip "Brightness" and "Use the brightness
  set on the KB7" with its "?" (since 2026-12-25; before, "Keep the KB7's
  brightness"). The brightness is the profile's stored level, which is also
  the level the lighting starts from while Commander runs, so the strip
  shows in both situations.
- Dock, Commander running:
  - **Lighting**: the four parts as rows, each with its name, a one-line
    summary (color dots and the effect, the keys, the names of the key
    states) and, for the three extras, its switch. "Remove lighting" at
    the foot of this card.
  - **Effect**: the choices for the selected part as tiles. For Base
    effect: One color, Wave, Breathing, Off.
  - **The choice's own card**, named after it ("Wave"): its settings and
    nothing else.
- Status lights: the middle card is the list of status lights with "Add status
  light", the right card the selected one (Name, Key, Where it shows,
  Color), with Remove in its head. The list scrolls inside its card from
  about five.
- Dock, Commander closed: one card with "A still of this
  lighting" or "One color", and the color. The cards are as high as
  their content.
- The hint for picking keys on the picture stands in the tools row while
  picking is on.

### KB7, Lighting, Advanced

The same page: same stage, same three cards in the same places.

- **Layers** takes the place of Lighting: a row per layer with its grip,
  name, summary and switch. The arrows for the order show on the selected
  layer only. "Add layer" and "Remove lighting" at the foot.
- **Effect** shows the kinds as the same tiles. It is where the kind of a
  layer that is being added is chosen. The kind of an existing layer
  cannot be changed, as today; its tile is shown as chosen and the others
  are not offered.
- **The layer's own card**: its settings, with Remove in its head.
- The same control for the same thing as in Simple view: the row of
  colors, Speed from Slow to Fast, Direction, and "Where it shows" with
  "Pick keys on the picture" and the keys below it or "Everywhere".
- The same words as in Simple view: Color and Colors; Key for the key
  that flips a state; Highlight keys for the layer that lights keys in one
  color; "Color while the status light is on".
- Removed: the marks "Required", "Default" and "Use default" beside each
  field and the line of explanation from the lighting engine under each
  field. A layer that lacks a value says so on its row.
- A layer with more settings than the card holds (Status light with Hold,
  Start and Blink; Ripple) scrolls inside its card.

### G703, Lighting

- Notice strip: the Logitech service, with both of its sentences and its
  button.
- Situation switch: "Mouse in use" and "Mouse idle" (since 2026-12-25;
  before, "In use" and "While lying still"); beside it, with "Mouse idle"
  chosen, "Dimmed", "Separate lighting", "Off".
- Stage: the mouse with a line from each lamp to a summary (the effect,
  its speed in words, the brightness). A click on a summary or a lamp
  selects that zone.
- Dock: **Effect** for the selected zone, with "Same as the logo" for the
  scroll wheel; **the effect's own card**; **Idle times** with the two
  times and their explanation.
- The line about Windows Dynamic Lighting under the dock.

### Buttons (KB7 and DisplayPad)

- The page shows what is set: the grid with the row of pages under it, the
  large preview of the selected button with "Copy to...", "Move to..." and
  Delete, and two cards, what the button shows and what it does. Each card has
  Change.
- A popup changes one button and saves it at once. "Step 5" says how.
- The pictures on the buttons are drawn by Commander as they are now.

### Settings

The same cards: General, Switching game profiles, Devices, Plugins, Files,
two beside each other where they are short, Files over the full width for
the paths. No text changes.

### The other pages

Mixer, Profile, Screen, Advanced, the G703's Buttons, Sensitivity and Advanced,
the game profile pages and Updates take the type, spacing, cards and button
ranks. Where their structure would change, a drawing comes first.

## Texts

Every text that is not in this table stays as it is in the window today.

| Where | Text | New or changed |
|---|---|---|
| KB7 Lighting, situation switch | Commander running, Commander closed | since 2026-12-25; before, In use (new on the KB7) and When Commander is not running |
| KB7 Lighting, first card | Lighting | new heading |
| KB7 Lighting, summary of Ripple | 1 color / 3 colors | new |
| KB7 Lighting, summary of Status lights | the names, or "6 status lights" from four | new |
| KB7 Lighting, summary of a part or layer on all keys | Everywhere | existing word, new place |
| KB7 Lighting, card with Commander closed | Shows | new heading |
| Advanced, beside Layers | Top first | replaces "The top layer covers the ones below it. Drag a layer, or use Up and Down, to change the order.", which becomes its tooltip (since 2026-12-25: "The top layer covers the ones below it. Drag a layer, or select it and use its arrows, to change the order.") |
| Advanced, layer kind | Highlight keys | replaces "Keys in one color" |
| Advanced, labels | Color, Colors | replace Color, Colors |
| Advanced, status light | Key | replaces Toggle |
| Advanced, status light | Color while the status light is on | replaces "Color while on." |
| Advanced, Length of a wave | Short, Long | new ends of the slider |
| Advanced | (removed) Required, Default, Use default | removed |
| Advanced, a layer that lacks a value | Needs a fix | new |
| G703 Lighting, third card | Idle times | new heading |
| Buttons, under the grid | Page | new label |

"Ripple when a key is pressed" in Simple view and "Ripple" as a layer in
Advanced stay two names: the first is a sentence on a switch, the second
the name of a kind.

## Constraints

- No change to the bridge calls, the state or the files: the golden test
  of the window's state stays as it is.
- The CSP of the page stays; no new dependency, no framework.
- Every step is checked by drawing the real pages with a stand-in for
  Commander at 1150 by 1060 and at 1600 wide, in both themes, and by the
  existing source tests; then in a test build on real devices.
- Keyboard use keeps working: the order of focus follows the skeleton
  (tabs, tools, stage, cards from left to right, save bar).

## Order of building

Each step can be shipped and judged on its own.

1. The foundations: the shell (sidebar with the mark and the status, no
   top bar), the type and spacing scale, the card, the two ranks of
   buttons. Every page gets them; no page changes its structure yet.
2. KB7 Lighting, Simple view, with the situation switch.
3. KB7 Lighting, Advanced.
4. G703 Lighting.
5. Buttons, the KB7's and the DisplayPad's.
6. Settings.
7. The other pages, with a drawing first where their structure changes.

## As built

### Step 1, the foundations

Built as a change of `web/index.html`, `web/app.css` and the class of a
number of buttons in the scripts. No text, no call and no structure of a
page changed.

- The shell. The top bar is gone. The sidebar is a raised panel, 232 px
  wide with 12 px around it: the helmet and the name at its top, the three
  groups in the middle (the part that scrolls when the window is low), the
  status at its foot. The dot and the text of the status are set by the
  same code as before, so a dot without a text still shows while the KB7 is
  not listed and no other device reports a game profile.
- The scale. The values of "Type, spacing, shapes" are custom properties at
  the top of `app.css`, and the rules take their sizes from them. The
  headings in muted capitals are ordinary letters now: the title, the card
  heading, the label in semibold at the size of the text, the note.
- The card. A section is one card with its heading inside; the card that
  used to stand inside a section and the panel around a tab have no frame
  of their own any more. Cards of fields are at most 760 px wide, and so is
  the picture of the keyboard; the panel of a button's settings is at most
  610 px, the Advanced view 1100 px.
- The buttons. Cut-corner: Save, Discard, Set lighting, Update, Duplicate,
  Restore default settings, Restore Commander settings, and the answers to
  a question. Small: Rename, Use the product name, Open folder, Open log,
  Check now, Refresh, Browse, Edit, Add step, Record keys, Copy to, Move
  to, Choose picture, Remove picture, Fit, Fill, Reset, Switch the service
  off. Small red text at the edge: Remove lighting, Delete (a button, a
  game profile, a profile of the KB7), Remove (a layer, a status light), and
  Factory reset the KB7 in its own card.

Where it differs from the text above:

- The group headings of the sidebar are 13 px semibold, the size of a
  note, so that they stay under the items they head.
- "Duplicate" kept the cut-corner button: it makes a profile at once.
  "Check now" and "Use the product name" are small buttons.
- Lighting and Buttons show their existing parts as cards, one under the
  other or side by side as before. Their stage and dock come with their
  own steps.
- The grid of the DisplayPad stands without its card below a window width
  of 940 px, because six places and the card's padding do not fit there.

Measured, on renderings of every page and tab at 1150 x 1060 and
1600 x 1060 in the dark theme and of the main pages in the light theme: no
page is wider than the window, and nothing is clipped.

The smallest window: Commander does not let the window get smaller than
900 x 600, which leaves the page about 884 x 561 px. At that size every
page was rendered: nothing is wider than the page, the sidebar scrolls its
groups by 26 px and keeps the name and the status in view, and the page
scrolls as a whole. The settings of a button stand under the grid there
instead of beside it. Tried below it as well, at 800 x 561 and 720 x 480:
all pages hold except the DisplayPad's grid, which needs 572 px and is cut
off by 61 px at 800. So 900 x 600 stays the smallest window, and the
pages are drawn for it.

### Step 2, KB7 Lighting, Simple view

Built in `web/lighting.js` and `web/app.css`. No call, no state and no file
changed: the draft, its checks and what is saved are the code they were.
Which situation, which part and which status light the tab shows is kept in
the page and is not saved.

- The tools. One row under the tabs: on the left "Commander running" and
  "Commander closed", on the right "Simple view" and "Advanced" as
  one switch, in place of the two buttons that stood in different places.
  Between them stand the hint while keys are picked on the picture, and the
  line that a lighting does not fit the simple view.
- The stage. The present drawing of the keyboard in the middle of a card
  over the page's width, with "Brightness" and "Use the brightness set on
  the KB7" in a strip along its lower edge, in both situations.
- The dock, Commander running. "Lighting" holds the four parts as rows: the name, the
  summary, and for the three extras a switch, which replaces the tick box.
  The summary is the colors as dots and the effect for Base effect,
  "1 color" or "3 colors" for Ripple, the keys as key caps for Highlight
  keys ("Everywhere" when they are all keys, "No keys yet" when there are
  none), and for Status lights their names, or "6 status lights" from four.
  "Remove lighting" is at the card's foot. "Effect" holds the four choices
  as tiles, each with a bar in the colors it has or would get. The third
  card is named after the choice and holds its settings.
- Status lights. The middle card is the list, each status light with its color, its
  name and its key, and "Add status light" under it. The right card is named
  after the selected state, with "Remove" in its head and Name, Key, Where
  it shows and Color under each other.
- The dock, Commander closed: one card "Shows" with the two
  choices and, for One color, the color. It is as high as its content.
- No lighting set: the dock holds the card with its line and "Set
  lighting". The situation switch stays, the view switch is not shown.
- The lines. The bar with the lines after a save, about a change outside
  Commander and about a save that failed stands above the tools. The lines
  about the preview and about the lighting as a whole stand under the
  stage. The line of a part stands in that part's card; the row of a part
  with such a line gets a red edge, and a save that fails shows "Commander
  running" with the first such part selected.
- The height. From a window of 1100 by 950 px the tab takes the rest of
  the page's height: the dock fills it, its cards are equally high, and
  what does not fit a card scrolls inside it, the list of status lights
  first. The picture's width follows the window's height
  (`190vh - 1512px`, between 396 and 760 px): the drawing is about ten
  keys high for nineteen wide, so every pixel of its height is one the
  dock loses. Where a card needs more height than the dock has, the
  picture gives up to a tenth of its own height, and
  never gets narrower than 396 px. A card that needs more than that still
  scrolls. All parts or layers are measured together, so the picture keeps
  its size when another one is selected, while something is edited and
  after a save. The save bar takes no height from a card that needs it: the
  dock then keeps the height it had, and the page scrolls under the bar.
  "Add color" stands after the last color, and a list with a few choices
  beside its label, so that at 1150 x 950 Wave with three colors fits its card. From 1100 by 950 px up a larger window never gives a
  smaller picture. In a lower window the page scrolls as a
  whole and the cards are as high as their content, the list of status
  lights to 300 px. In a window narrower than 1100 px the list of parts
  takes the full width and the cards of the selected part stand under it,
  two beside each other.

Where it differs from the text above:

- The heading "Extras" is gone with the section it headed: the three
  extras are rows of the card "Lighting". "Base effect" is the name of a
  row and "Commander closed" a choice of the situation
  switch, where both were headings.
- An extra that is switched off cannot be selected: it has nothing to
  show in the other cards. Its row carries the name and the switch;
  switching it on selects it.
- Ripple and Highlight keys have no choice to make, so they have no
  "Effect" card: their own card, named after the part, takes the room of
  both cards. It is mostly empty at the usual size.
- "Where it shows" is the label over the keys of Highlight keys too, not
  only of a status light, and in both cards the labels stand over their
  control where they stood beside it.
- Selecting another part or another status light ends a pick on the picture
  and a recording of a key, since their buttons are no longer in view.
- The tools and the stage are shared with Advanced, so that the view
  switch has one place. In Advanced the situation switch shows the card
  "Shows" in place of the layers; nothing else of Advanced changed, and it
  keeps its width of 1100 px and scrolls with the page as before.
- The picture shows the lighting in use in both situations, as it did. It
  does not draw what the keyboard shows without Commander.
- The tiles of the base effect and the rows have the corner of the scale,
  8 px, in place of the cut-corner cards the choices were.
- The dock's least height is 288 px, 300 less one spacing step, so that
  the page does not scroll by a few pixels while both the save bar and the
  bar of a failed save show.

Measured, on renderings without a window (a headless browser, the page's
own content security policy in force, a stand-in for Commander) of 24
states: Base effect with each of its four choices, each extra selected,
one, three and six status lights, a key being recorded, picking on, all
extras off, no lighting set, both choices for when Commander is not
running, an unsaved change, a failed save, the lines after a save, and
Advanced.

| Window | Page against its view | Notes |
|---|---|---|
| 1150 x 1060, dark and light | 1060 of 1060 in every state of Simple view | picture 518 x 283, dock 413 high, 360 with the save bar, 350 with the lines after a save, 297 after a failed save |
| 1134 x 1021, the page of a window of 1150 x 1060 | 1021 of 1021 | picture 444 x 244, dock as above |
| 1600 x 1060 | 1060 of 1060 | picture 518 x 283, cards 500, 384 and 384 wide |
| 900 x 600 | 1102 to 1370 of 600: the page scrolls as a whole | picture 420 x 231, the list of parts 600 wide, two cards of 292 under it |
| Advanced, 1150 x 1060 | 1531 of 1060, it scrolls with the page | not restructured in this step |

A card that can scroll keeps the room of its scroll bar in its padding, so
nothing in it moves or wraps when the bar appears. At 1100 x 1000, the
least size that fills, the card of a status light scrolls inside by 2 px.

Nothing is wider than the page in any of them. Inside a card two things
scroll: the list of six status lights (369 of 302 px), and the card
"Lighting" after a failed save while the save bar shows (346 of 295 px).
The key caps in a summary are one line and are cut at the row's end; with
sixteen highlighted keys that happens at 1150 px.

### Step 3, KB7 Lighting, Advanced

Built in `web/lightadv.js`, `web/lighting.js` and `web/app.css`. No call, no
state and no file changed: the stack, its checks, the errors and what is
saved are the code they were, and the engine's declarations of the effects
are untouched. Which layer is selected and whether one is being added is
kept in the page and is not saved.

- The cards. The three cards stand in the dock in the places of the simple
  view's, with the same classes: the dock fills the height the same way,
  and below 1100 px the list takes the full width and the other two stand
  under it. The advanced view no longer has a width or a layout of its
  own.
- Layers. A row per layer, top first, as a part of the simple view: the
  grip, the name over its summary, and the switch. The summary is the
  colors as dots, the name of a status light, and where it shows: the keys
  as key caps, "Everywhere", or "No keys yet" for a kind that lights only
  keys. A layer that is switched off says "Off", one that misses a value or
  has a line from Commander says "Needs a fix" in red, with a red edge.
  Two small arrows, one above the other, stand between the grip and the
  name on the selected row only; the other rows keep their room free, so
  nothing moves. A click in that empty room selects the layer, as a click on
  its name does. A name that does not fit is cut with "…" and shown in full
  on hover. Dragging a row still
  reorders. "Top first" stands beside the heading, with the old sentence
  as its tooltip. "Add layer" and "Remove lighting" are at the foot; the
  list scrolls inside the card from about five layers.
- Effect. The kinds as tiles, in the order One color, Highlight keys,
  Wave, Breathing, Ripple, Status light, each with a bar in its colors. For a
  layer that exists, its tile shows as chosen and the others are disabled
  and dimmed. Under the tiles stands "Where it shows" for the selected
  layer: "Pick keys on the picture", under it the keys or "Everywhere"
  ("No keys yet" for a kind that lights only keys), and an "Everywhere"
  button beside the first while keys are picked, so a layer goes back to
  the whole keyboard with one click.
- Adding a layer. "Add layer" is a switch: pressed, the card of the layer
  goes, the Effect card takes its room, every tile is offered and the
  focus moves to the first one. Choosing a tile puts a layer of that kind
  on top and selects it, and a kind that lights only keys starts the
  picking on the picture, as the select and its button did. Pressing "Add
  layer" again, or selecting a layer, leaves it without a change. A
  lighting without layers is always adding.
- The layer's card, named after its kind, with "Remove" in its head. Each
  setting is a label over its control, as in the simple view. The row of
  colors, the color, Direction and "Where it shows" are the simple
  view's controls. A speed slider runs from Slow to Fast, on the same log
  scale as the simple view's for a speed that spans a wide range (the
  wave's and the ripple's), and the wave's length from Short to Long. A
  slider's exact value is a number field beside its label.
- The words. The labels come from the names of the settings in the
  engine's declarations; the page maps `color`, `colors` and `toggle` to
  Color, Colors and Key and keeps every other name as it was. The kind
  `fixed` is called Highlight keys. A status light's color has "Color while
  the state is on" as its accessible name, as in the simple view.
- Removed: "Required", "Default", "Use default" and the line of the engine
  under each field. The default stays in reach without them: a number
  field shows the default as its placeholder and emptying it leaves the
  setting out, as before; an optional color has "Remove" beside it (the
  ripple's, which then shows "Add color"), removing the last color of an
  optional list leaves the list out, and an optional key has "No key". A
  choice keeps its list; picking the value the default has writes that
  value.

Where it differs from the text above:

- "Where it shows" stands in the Effect card, under the tiles, as in the
  drawing, not in the layer's card. With it the layer's card holds only
  the effect's own settings, and the Effect card is not half empty.
- The engine's description of a kind ("A color gradient that travels
  across the keyboard.") is the tooltip of the layer card's heading, where
  it was a line under it: the removal names the lines under the fields,
  this one had the same look and took two to three lines of the card.
  "Commander does not know this effect." stays a line.
- "Off" stays on the row of a layer that is switched off, as it was. In the
  simple view an extra that is off cannot be selected; a layer can, so its
  row says why it shows nothing.
- The engine's own text "Color while on." is not changed: no line under a
  field is shown any more, and the new words are the color's accessible
  name in the window, where the simple view has them.
- "Remove lighting" is new in Advanced, as the design says; before, the
  lighting went only with its last layer, which still works.
- "Up" and "Down" kept their words where the drawing had arrows, until
  2026-12-25: beside the switch they left the name so little room that a
  narrow list broke it into letters.

Measured, on renderings without a window (a headless browser, the page's
own content security policy in force, a stand-in for Commander) of 23
states: each of the six kinds selected, adding a layer, a new Highlight
keys layer that needs a fix with picking on, picking on a wave, nine
layers, a lighting that does not fit the simple view, an unsaved change,
and the simple view with a wave and with six status lights.

| Window | Page against its view | Notes |
|---|---|---|
| 1150 x 1060, dark and light | 1060 of 1060 in every state (was 1531 of 1060) | cards 322, 248 and 248 wide, dock 413 high, 360 with the save bar, 350 with the line that a lighting does not fit |
| 1600 x 1060 | 1060 of 1060 | cards 500, 384 and 384 wide |
| 900 x 600 | 1145 to 1640 of 600: the page scrolls as a whole | the list 600 wide, two cards of 292 under it |

Nothing is wider than the page in any of them. What scrolls inside its
card at 1150 x 1060: the layer's card for a wave (448 of 411 px), a key
state with Hold, Start and Blink (513 of 411) and a ripple with its eight
settings (717 of 411; 679 at 1600); the list of nine layers (534 of
301). With the save bar the Effect card of a kind that lights only keys
scrolls by up to 46 px, for its line about the picked keys. One color,
Breathing and Highlight keys fit their cards. The simple view measures as
in step 2.

### Step 4, G703 Lighting and Buttons

Built in `web/mousepic.js` (new), `web/mouse.js`, `web/app.js` (the head of
a device module's page) and `web/app.css`. No call, no state and no file
changed; which zone, button and situation is selected is kept in the page
and is not saved. The only new text is "Idle times".

- The picture of the mouse. A line drawing made by the page's own script
  as SVG: an outline (a rounded superellipse), the two main buttons as the
  areas left and right of the middle line above an arc, the wheel, the DPI
  button behind it, the two side buttons, and the logo lamp as a plain dot.
  Nothing of it is taken from the maker. A lit lamp is filled with its
  color at its brightness (a color cycle as a gradient); a lamp that is
  off is drawn open. The selected part has a ring in the accent color.
- The table. `MODELS` in `mousepic.js` holds per model where its buttons
  and lamps are, in the drawing's units (the outline is 194 by 326): an
  `area` for a main button, a `wheel`, a `top` button behind it, a `side`
  button on the left edge, a `dot` lamp, and a lamp `on` a button (the
  G703's scroll wheel lights the wheel), each with the side its summary
  stands on. The order is the order of the page's `BUTTON_NAMES` and
  `ZONE_NAMES`; the table holds no names, so every text stays in
  `mouse.js`.
- The stage. The mouse in the middle of the card, at the same size and the
  same place across on both tabs, with each summary on the left or right
  and a line from the part to it. Summaries that would touch move as a
  block, centered on their parts, so the lines fan out and never cross.
  The stage is 300 px high at the usual size, 264 to 312 px by the
  window's height. The summaries are the keyboard's way in: each is a
  button with the part's name, and the picture is hidden from screen
  readers. A click on a part or its summary selects it.
- Lighting. A notice strip for the Logitech service on top, its two
  sentences beside its button (or the line that it is switched off). The
  tools: "Mouse in use" and "Mouse idle", and beside them, with "Mouse idle"
  chosen, "Dimmed", "Separate lighting", "Off". The stage shows
  the lamps of the chosen situation, each with its summary (effect, speed
  in words, brightness, joined by " · "; "Same as the logo" for a scroll
  wheel that follows it). The dock: Effect with the effects as tiles in
  the KB7's order (One color, Color cycle, Breathing, Off), with "Same
  as the logo" for the scroll wheel; the effect's own card (Color, Speed,
  Brightness); Idle times with the two times over their explanation, in
  the third place in every situation. The line about Windows Dynamic
  Lighting stands under the dock.
- Buttons. The stage shows every button with what it does today. Left
  click and Right click keep their function: their summaries are muted
  with a dashed edge, and their card shows the binding as before. Under
  the stage the selected button's card, over the full width, with its
  controls as they were: Mouse button, Key, DPI function, Nothing and what
  each needs, Record and Stop for a key.
- Rename stands on the right of the page's head, on every device module's
  page (the G703 and the DisplayPad).

Where it differs from the text above:

- Under Dimmed the stage shows the lighting in use at the dimmed
  brightness and selects nothing; the dock holds a card "Dimmed" (the
  choice's own label) with its Brightness, and Idle times. Under Off the
  lamps are drawn open and the dock holds only Idle times. A lighting of
  its own selects a zone as Mouse in use does.
- When the effect has no card of its own (Off, set in other software, or
  "Same as the logo") the Effect card takes the room of two.
- The Buttons tab has no tools above the stage; the mouse stands higher
  there than on the Lighting tab. See "Left open".
- The main buttons' anchors sit near their front, so the line of Right
  click passes over the wheel's line; Wheel click and DPI button cross the
  right button's surface, not a line of the drawing.

Measured, on renderings without a window (a headless browser, the page's
own content security policy in force, a stand-in for Commander) of 17
states: Lighting with the logo selected, the scroll wheel selected with
"Same as the logo" off and on, every effect, the service running, switched
off and absent, while lying still with Dimmed, a lighting of its own and
Off, a lamp off, an unsaved change, an effect set in other software, G HUB
in charge; Buttons with a mouse button, a key, a DPI function, Nothing, a
fixed button selected and a recording.

| Window | Page against its view | Notes |
|---|---|---|
| 1150 x 1060, dark and light | 1060 of 1060 in every state but G HUB in charge (1093) | stage 824 x 300, mouse 164 x 276; Lighting cards 256, 256 and 307 wide, 294 to 455 high; the button's card 850 wide, 110 to 153 high |
| 1600 x 1060 | 1060 of 1060 | stage 1274 x 300, cards 396, 396 and 476 wide |
| 900 x 600 | Lighting 968 to 1195 of 600, Buttons 630 of 600: the page scrolls as a whole | stage 574 x 264; Effect and its card side by side, Idle times under them |

Nothing is wider than the page in any of them, no summary touches another
or the mouse, and no card scrolls inside except Idle times with G HUB in
charge, by 2 px.

### Step 5, Buttons (KB7 and DisplayPad)

Built anew on 2026-12-25 in `web/buttons/`, with the KB7's description in
`web/kb7buttons.js` and the DisplayPad's in `web/displaypad.js`. It took the
place of the stage and dock of this step, which had every setting of a button on
the page at once. The pictures on the buttons are drawn as before.

- The page shows, the popup changes. A click selects a button; Change in one of
  the two cards, a click on the large preview, Enter, or an empty place opens
  the popup.
- The page grows up to 1100 px wide and stands at the left. Its sizes follow the
  shape of the grid and the room beside the sidebar (`sizes.js`), never the name
  of a device. A tall grid, such as the KB7's, has the preview and the cards
  beside it, a wide one, such as the DisplayPad's, has the cards under it.
- Under the grid stands the row of pages, as wide as the grid, only for a device
  with more than one page. How many pictures are in use stands in the line under
  the KB7's name.
- The game profiles stand above the tabs. A button dragged onto one of them moves
  there, with Ctrl held it is copied.
- Under the cards stand the lines of the page: what a save did, what was left
  out of a move, the device's own line, and the hint about dragging.
- A button with a problem has a mark in the grid, and the sentence stands in the
  card it belongs to.
- The popup takes a new button through three steps: what it shows, how it looks,
  what it does. Next is the blue button in the first two, Save in the last. With
  Change it opens the part it belongs to, and Save is there right away. The large
  preview stands beside the steps, and a small view of the whole device shows
  where the button is.
- What goes one level deeper (all icons, any color, the question before holding
  goes off) takes the place of the step, with Back.
- Moving, copying and deleting on the page wait for the save bar, also together
  with other game profiles and devices. The popup's Save saves its button alone,
  unless that button has a change of its own that waits: then it saves everything
  that waits.
- The picture shown while the PC is locked is on the DisplayPad's Screen tab, and
  this step does not change it.

Left out on purpose: the settings can't be folded away, as the page has none, and
the title of a button with a picture of its own isn't drawn.

Measured in a real browser by the tests in `internal/gui/browsertest`, whose names
start with `button`: the sizes and distances, the contrast in both themes, the
page beside every width of the sidebar, long names, and words twice as long.

### Step 6, Settings

Built in `web/app.js` (the functions of the Settings page only) and
`web/app.css`. No call, no state, no file and no text changed, and every
card keeps its heading and its controls.

- The cards stand in rows in a grid (`.sgrid`) over the page's width, up
  to 1100 px, in the order they had: General, Theme, Battery in the
  notification area, Switching game profiles, Devices, Plugins, Files. The
  order of the focus is that order, so it runs left to right and top to
  bottom.
- The four short cards (class `half`) stand two beside each other: General
  with Theme, the battery with Switching game profiles. The two of a row
  are equally high. Each needs at least 340 px; below that, as at 900 px,
  every card has the row to itself. A short card without a partner, the
  switching card while there is no battery to show, has its row alone.
- Devices and Plugins (class `cols`) are over the full width, with the
  devices and the plugins beside each other in at most three columns, the
  same columns in both cards; the line of explanation of Devices and the
  line that no plugin was found stand over the columns. The question
  before the KB7 is switched off, and the one before a plugin is switched
  on, stood under their switch in its column. Since then both open as a
  dialog over the window.
- Files is over the full width, the two paths under each other. Open
  folder and Open log have the same width, so the two paths end at the
  same place.
- Later the page got tabs, as the device pages have (`tabBar`): General
  (General and Theme beside each other, under them the card "Notification
  area", the battery's card with the label "Battery"), Devices, Game
  profiles, Plugins, and Logging and files (the card Files). Each tab's cards
  stand in the grid as above.

Where it differs from the text above:

- The design names five cards. Theme and "Battery in the notification
  area" are cards of their own as well; they stay so, each in a pair, as no
  option moves to another card.
- Devices is not one of the cards beside each other: its explanation and
  its three devices need the width, and with the devices under each other
  the card was 331 px high at 760 px wide, against 186 for Plugins, so a
  pair of the two leaves Plugins half empty. Its devices stand in
  columns inside it, a change of the inside of the card. Plugins follows
  it so the two cards share their columns.
- The grid stops at 1100 px, the width the Advanced view had, and not at
  the page's width: at 1600 px the cards of General and Theme are 542 px
  wide, and wider would only add empty room.

Measured, on renderings without a window (a headless browser, the page's
own content security policy in force, a stand-in for Commander with three
devices, two plugins and the battery of the G703 chosen) of 12 states: the
page as it is, the KB7 switched off, every device switched off, no plugins,
a plugin with a long log line on a portable Commander, the battery in its
own icon, no battery to show, and the two questions open.

| Window | Page against its view (was) | Notes |
|---|---|---|
| 1150 x 1060, dark and light | 1134 of 1060 (1621) | cards 417 and 850 wide; General and Theme 164 high, the battery and switching 245 |
| 1150 x 1060, no battery to show | 1060 of 1060 | Switching game profiles over the full width |
| 1150 x 1060, every device off | 1060 of 1060 | |
| 1150 x 1060, no plugins | 1094 of 1060 | |
| 1150 x 1060, a long log line | 1233 of 1060 | the line takes four lines in its column |
| 1150 x 1060, both questions open | 1468 of 1060 | |
| 1600 x 1060 | 1079 of 1060 (1621) | cards 542 and 1100 wide |
| 900 x 600 | 1517 of 600 (1621): the page scrolls as a whole | every card 600 wide, the devices in two columns |

So at the usual size the page scrolls by 74 px while a battery is shown
in the notification area, by 34 px without plugins, and not at all while
there is no battery to show. Nothing is wider than the page in any of
them, and nothing scrolls inside a card.

### Step 7, the other pages

Built in `web/profile.js`, `web/screen.js`, `web/defaults.js`, `web/mouse.js`
and `web/app.css`, for the KB7's Mixer, Profile, Screen and Defaults tabs,
the G703's Sensitivity and Defaults tabs, the DisplayPad's Screen tab and
Updates. No call, no state, no file and no text changed. Every control
stayed on its tab, in its order, and the order of the focus is the order it
was. None of these tabs has a stage: they are cards, at most 760 px wide as
every card of fields.

- KB7, Mixer. The line about the KB7's mixer page stands over two cards,
  System volume and Programs, each with its heading and a row per volume.
  The tab was one card with the two as groups in it.
- KB7, Profile. One card without a heading: Duplicate with Delete at the
  card's right edge, and under them the line of a duplicate and the line
  of a delete, which stood under the card. The lines Slot and Used by went
  with one place for each game profile, and the question before a delete
  is the dialog of the game profile's delete. The tab is gone since
  2026-12-25 (`one-profile.md`, "Duplicate").
- KB7, Screen. One card: the choice, its explanation, and the line after a
  save, which stood under the card.
- KB7, Defaults. The Defaults card holds its two lines, Restore default
  settings with its hint, the question, then over a line what is on the
  KB7 while Commander leaves it alone with Restore Commander settings, and
  over a line its foot: the line about pictures and "Save the KB7 as it is
  now as its default settings", with its question. The Factory reset card
  holds its question. The buttons and questions stood between and under
  the cards. Since then the three questions open as a dialog over the
  window.
- G703, Sensitivity. A card each for DPI levels, Default DPI and Report rate,
  in that order, where the tab was one card with three labels. Remove of a
  DPI level is the small red text of an action that destroys.
- G703, Defaults. One card with its two lines, Restore default settings
  and its question, which stood under it. Since then the question opens
  as a dialog over the window.
- G703, Buttons. Checked against step 4: the stage and the card of the
  selected button are in the same language; nothing changed.
- DisplayPad, Screen. The two cards, Brightness and Picture while the PC
  is locked, kept their content; the parts in them keep the steps of the
  scale (the file's name, its buttons, the preview, its line, Zoom).
- Updates. Nothing changed: the page was already one card with the
  version at the size of a card heading, Check now as the small button and
  Update as the one primary button.

Where it differs from the text above:

- The design asks for two cards beside each other where the content
  allows. None of these tabs has such a pair: System volume and
  Brightness are one row each beside a card several times as high, and
  Default DPI beside Report rate leaves its choice of up to five levels
  too narrow at 1150 px, so it would wrap. They stand under each other.
- The questions before Restore default settings, saving the defaults
  again and Factory reset keep their look, a box in the accent
  color with the two answers, in the card of what they ask about. Since
  then they open as a dialog over the window, as the delete of a game
  profile does.
- "Save as default settings" keeps the look of a
  link: something done seldom.

Measured, on renderings without a window (a headless browser, the page's
own content security policy in force, a stand-in for Commander) of 19
states, each before and after: every tab as it opens, the delete question,
an unsaved Screen tab, the KB7 not in use by Commander, each question of
the Defaults tabs, an unsaved Sensitivity tab, a lock picture, and Updates with
a newer version, without one and as a development build. The visible texts
and the order of the focus are the same before and after in all of them.

| Window | Page against its view | Notes |
|---|---|---|
| 1150 x 1060, dark and light | 1060 of 1060 in every state | cards 760 wide; the KB7's Defaults card 271 high, 424 with its question |
| 1600 x 1060, dark and light | 1060 of 1060 | as at 1150 |
| 900 x 600 | Mixer, Profile, both Screen tabs without a lock picture, the G703's Defaults and Updates fit; the KB7's Defaults 682 of 600 (673 before), Sensitivity 703 (600), the DisplayPad's Screen with a picture 752 (732): the page scrolls as a whole | cards 600 wide |

Nothing is wider than the page in any of them, and nothing scrolls inside
a card.

#### The game profile pages, New and the dialogs

Built in `web/games.js` (two class names) and `web/app.css`, after one place
for each game profile (`docs/design/one-profile.md`). No call, no state, no
file and no text changed; every control kept its card, its order and its
place in the order of the focus.

- The cards. Name, "Linked program" and "What each device does" are
  cards of fields with their heading inside, at most 760 px wide; on New
  "Load a kept game profile" follows them. The default profile's page has
  no "Linked program", as before. The labels, fields and hints are the
  ones of the other pages: "Short name" over its field, its hint under it.
- What each device does. Each row has the device's name in a label column
  of 96 px, what the device does in the rest of the row, and at the row's
  right end the count of the places in use with "Put on the {device}" or
  "Take off the {device}" and Edit. Every row is as high as a small button,
  so the rows have one pitch whether or not they hold buttons. The line
  that all places are in use stands under what its row says, not under the
  device's name. The count and the buttons stood right after the text, so
  they moved with its length.
- Under the cards: the line about what happens when the program ends, then
  "Make this the default profile" as a small button with Delete as the
  small red text at the right edge, at the width of the cards. The question
  before making a game profile the default profile is the window's banner
  with its two answers, the first the one primary button of the page, as
  the questions of the Defaults tabs. The line was as wide as the page.
  Since then the question opens as a dialog over the window.
- The dialogs. The delete and the Take off question are the work dialog,
  420 px wide, with the question as its heading and the answers in a row
  under it; the delete has the box that deletes the files and its line
  between them. The box now starts at the heading's left edge and its line
  under the box's label, where the box stood 4 px in.
- New. The kept game profiles are small buttons in a row; the line that
  there are none stands right under the heading.
- KB7, Profile. The card without a heading holds Duplicate and Delete at
  its top, where they had the space of a heading above them (36 px against
  20 below), and it is at most 760 px wide as the other cards; it took the
  page's width.

Found in the pass over the whole window and fixed, as style alone:

- Every tick box stood 4 px in from its column (the browser's margin): on
  the Buttons tab, the Lighting tab's strip, the G703's tabs, Settings and
  the delete dialog. It starts at the column's edge now, as the labels over
  it.
- "Show it as" under the battery's choice in Settings was plain text,
  where every label over a control is semibold, and stood 4 px over its
  choice where the others stand 8 px.
- Gone, as nothing used them any more: the width of the banner on the game
  profile pages (the banner has it), the gap of the kept game profiles (the
  row has it), and the question in the Profile tab.

Measured, on renderings without a window (a headless browser, the page's
own content security policy in force, a stand-in for Commander) of 18
states before and after: a game profile on the KB7 and one off it, all
places in use after Put on, an unsaved change, the question before making
the default profile, both dialogs, the default profile's page, New with and
without kept game profiles and with no place free, the KB7's Profile tab
with and without a free place and with its dialog, and 16 views of every
page and tab of the window for the pass. The visible texts, the
accessible names and the order of the focus are the same before and after
in all of them.

| Window | Page against its view | Notes |
|---|---|---|
| 1150 x 1060, dark and light | 1060 of 1060 on every game profile page and New | cards 760 wide; What each device does 190 high (was 172); the dialogs 420 x 205 and 420 x 188 |
| 1600 x 1060, dark and light | 1060 of 1060 | as at 1150 |
| 900 x 600 | a game profile 737 of 600 (719 before), New with kept game profiles 781 (755): the page scrolls as a whole | cards 600 wide |

Nothing is wider than the page in any of them, and nothing scrolls inside
a card.

### The sidebar, step 1: marks before the names

Every row of the sidebar (the game profiles, "+ New", the devices,
Settings, Updates, Help) has one 16 px column before its name, 10 px from
the row's edge, so every name starts 36 px into its row, at the same x in
every group. "+ New" has its plus in that column; a device has its mark
there; the other rows leave it empty for now. The version moved to the
sidebar's foot (step 2), and "active" to the bar of step 4.

A device's row has its name and its mark, and no words beside it. The mark
follows one rule for every device, decided in `devicemarks.js` from the state's
fields (`phase`, `failed`, `reloading`, and the keyboard's `waiting`,
`connected` and `rest`; for a device module, its `connected`), never from
the status text:

| Mark | Means | KB7 | G703, DisplayPad |
|---|---|---|---|
| green dot (`--ok`), 10 px | the device works | connected and running; also while Commander writes to it (applying, reloading), when the work dialog shows how far | connected |
| hollow ring (`--text-muted`), 10 px, 2 px line | not in use or not connected | not connected, starting, stopped, and the three rest states | not connected |
| warning triangle (`--warm`) | something is wrong and the user must act | not responding (`waiting` "replug"), failed, waiting for Swarm II or another program | |

The marks differ in shape, so the state is never carried by color alone.
Every mark is a plain element in the row's column, inside the row's one
button: a device row is one Tab stop, like every other row, and its focus
shows as the row's outline. Clicking the mark is clicking the row. For a
screen reader the row's name is followed by the state: "connected" after
a dot, the popover's first line after a ring or a triangle, without the
device's name when the line starts with it ("KB7 not responding", "G703
not connected", "KB7 Stopped"). The sidebar's one popover, an element
of its own in the body with the role `tooltip`, opens when a row with a
ring or a triangle gets the keyboard's focus (the row matches
`:focus-visible`) and while the pointer is over the mark; a click on the
row never opens it. While it shows, the row points to it with
`aria-describedby`. It opens 12 px to the right of the sidebar over the
page, centered on the row where the window has the room, and never over
the sidebar. Escape, the row losing the focus, and the pointer leaving the
mark (after a short grace in which it can move onto the popover) close it;
a row closes only its own popover. The pointer's mark goes first; when it
closes, the row with the keyboard's focus shows its popover again. Escape
keeps it closed for that row until the row loses the focus. Who opened it
is remembered, not read again from the focus. A redraw of the sidebar
keeps it with the same row, with the row's lines, and does not cancel a
close that is pending. Its first line, in semibold, names the state; then the
explanation:

| State | Popover |
|---|---|
| not responding | KB7 not responding / Close the menu on the KB7's screen. / If that doesn't help, unplug the KB7 and plug it back in. |
| failed | KB7 error / the error Commander has, when it has one |
| any other | the status as the title bar shows it ("Waiting for Swarm II to close", "KB7 not connected", "Stopped", "KB7 on factory settings"); for a module, its name and "not connected" |

The triangle pulses when its state appears: from the warning color to the
error color (`--bad`) and back, 1.6 s, three times, then still, in CSS and
only where motion is welcome. The time the state began is kept per device,
and a redraw of the sidebar gives the new triangle a negative delay from
it, so the pulses go on where they were instead of starting again. On the
row of the page shown the triangle takes `--warm-on-glow` and
`--bad-on-glow`.

The sidebar keeps its width (232 px, or what step 5 lets the user drag it
to): no text makes it wider (it has `min-width: 0`;
before, a long status pushed it past 500 px). Every row and the status at
its foot are one line, cut with an ellipsis, with the whole text in their
title.

Measured on renderings in both themes at 1143 x 760 and 900 x 760: the
sidebar 232 px wide in every state, every name at x 61, the popover from
x 256 (the sidebar ends at 244) to at most 598. Contrast against the row
(and against the glow of the page shown): dot 10.0 (7.7) dark, 5.9 (4.9)
light; ring 7.5 (5.7), 7.8 (6.4); triangle 8.4 (6.5), 4.9 (5.3); the
triangle at its error color 5.9 (4.5), 5.6 (6.1); the popover's text 15.2
and 18.2.

### The sidebar, step 2: the foot

Under the status, at the bottom of the sidebar, is its foot: one line
with GitHub's mark (the Octicons mark-github path) in the column of the
marks, Commander's version where the names start, and "update available" in
`--warm` beside it while an update is on offer (the `update` answer has
`available`). Every check that finds an update, the automatic ones
included, has Commander send the window the `update` event with that
answer (`updater.setOnOffer`, `control.Service.UpdateFound`), so the foot
and the Updates row show it without a visit to Updates. The version left
the Updates row. The mark is a 24 px
button around the 16 px column, named "Commander on GitHub", with the
focus ring inside it; it takes `--text-muted`, and `--text` under the
pointer. Its click makes the `openProject` call, and Commander opens
`ProjectURL` (`internal/control`) through `Deps.Open`: the window names no
address. The foot's nodes are made once, so a redraw keeps the focus on
the mark. What does not fit is cut with an ellipsis, the version first,
and the title has it whole; the foot sets no width.

Measured on renderings in both themes at 900 x 760 and 1600 x 760: the
mark's 16 px at x 35 to 51, centered on the column's axis (x 43) as the
marks of the rows; the version at x 61, as every name. Contrast against
the sidebar: the mark and the version 7.4 dark, 7.8 light; "update available"
8.4 dark, 4.9 light. With the sidebar at 232 px, "v0.3.0-beta.0.18"
beside "update available" is cut to "v0.3.0-beta…".

### The sidebar, step 3: icons for Settings, Updates and Help

Settings, Updates and Help have an icon in the column of the marks, as
"+ New" has its plus: a gear (eight teeth, worked out in `gearPath`), a
download arrow over a tray, and a question mark in a circle, 16 px, drawn
with a 1.5 px line in `--text-muted`, and in `--link-on-glow` on the row
of the page shown. `iconRow` puts every icon in its row, the plus
included. While an update is on offer, a dot in `--warm`
(`--warm-on-glow` on the page shown) sits on the arrow's top right
corner; it does not move, as motion is kept for a problem, and the words
for it are the foot's "update available".

Since 2026-12-26 the gear has the same dot while a plugin is off because Commander
turned it off (`web/attention.js`, which draws both dots and times every pulse). That one
is a problem, so it pulses when it appears, in the triangle's form: from `--warm` to
`--bad` and back, 1.6 s, three times. A screen reader hears "plugin turned off" after
the row's name. Measured from the pixels of renderings: the dot 8.4 dark and 4.9 light
on its row, 6.6 and 4.0 under the pointer, 6.6 and 5.3 on the glow of the page shown;
halfway a pulse 5.9 and 5.6, 4.6 and 4.6, 4.6 and 6.1.

The Plugins tab in Settings has the same dot after its name, 8 px wide, 6 px behind the
name and level with the middle of the small letters. It stands in the line, as the warning
triangle of a tab does, so the tabs after it move by its room while it shows, and the line
under the selected tab and the ring of the focus take it in. With the triangle too, the
order is name, dot, triangle, 6 px apart. Both dots stay while the Plugins tab is open,
even once the plugin's line was seen, and go when the tab is left; turning the plugin on
takes them away at once. It pulses the first time Settings shows it, not on every visit. Against the page it
has 9.2 dark and 4.5 light, halfway a pulse 6.5 and 5.2.

Measured on renderings in both themes at 900 x 760 and 1600 x 760: every
icon centered on x 43, every name at x 61. Contrast of the icons against
the row 7.4 dark and 7.8 light, against the glow of the page shown 5.4
and 5.6; the dot 8.4 and 4.9, on the glow 6.5 and 5.3.

### The sidebar, step 4: the active game profile

The game profile that is active has a bar in the column of the marks, 3
by 16 px with 1 px rounded corners, centered on the column's axis where
the devices have their dots: a shape of its own, so a dot keeps one
meaning. It takes `--link`, and `--link-on-glow` on the row of the page
shown. No word stands beside the name any more: "active" follows the name
for a screen reader, and is the title of the bar's place in the column,
shown when the pointer rests on it (`profileRow`). Without an active game
profile no row has the bar.

Measured from the pixels of renderings at 900 x 760: the bar against its
row 6.96 dark and 5.35 light, on the glow of the page shown 5.42 and
5.57, on a row under the pointer 5.41 and 4.36.

### The sidebar, step 5: its width

The sidebar's right edge can be dragged, in the form of the side panes of
VS Code and Explorer: a strip of 9 px over the edge (`.side-grip`, nothing
to see) shows the resize cursor, and the pointer drags it; a double click
puts the default back. The strip is a `separator` (`aria-orientation`
vertical, with `aria-valuenow`, `aria-valuemin` and `aria-valuemax`) and a
Tab stop: its focus outline shows the keyboard's focus, the arrow keys move
it 8 px, Home and End go to the limits. It has no accessible name yet: the
window has no word for it.

The width is between 180 px (VS Code's side bar stops at 170; the marks,
a few letters of every name and the foot stay in view) and 480 px, and
232 px, the width it always had, by default. The window also keeps 600 px
for the page, so in a narrow window the width shown can be less than the
one kept; it comes back when the window is wider. Nothing in the sidebar
sets its width: a name, the status or the version that does not fit is
cut with an ellipsis and has the whole text in its title.

Commander keeps the width in `settings.toml` (`side_width`, through
`appdata.SaveSideWidth`, the `saveSettings` call's `sideWidth`), and the
`settings` answer brings it back with the limits and the default. A width
outside the limits is held to them, on load and on save; a missing value
is the default. The window process reads the width before the page loads
and serves it as `start.css` (`:root { --side-w: ... }`, linked after
`app.css`), so the first paint already has it; the page starts from that
and the `settings` answer brings the same value. The window saves when the
drag or the key is let go, or when the separator loses the focus, never
while it moves. Escape during a drag puts back the width it started from
and saves nothing. While a drag runs, the document has the resize cursor
and selects no text. Ctrl, Alt or Meta with a key leave the width alone.
A save that fails leaves the width as it is for that window and is tried
again at the next release, also of the same width.

### The sidebar, step 6: the order of its rows (2026-12-29)

The rows under Devices can be put in another order, and so can the rows under
Game profiles. The default profile stays first and New last; a row never leaves
its group, and a group with one row to move has no grip and no menu.

- A row under the pointer, or with the keyboard's focus, shows the grip of the
  lighting's layers (`.lgrip`) at its right end. Only then does it take room.
- A drag starts after 5 px, so a click still opens the page. The row is dimmed,
  a copy of it (`.nav-carry`) follows the pointer, and the row whose place it
  takes has the dashed outline of the layers, in `--focus` so that it reaches 3:1
  in the light theme too. Within 28 px of the list's top or bottom the list
  scrolls. Escape, another window, and letting go outside the group change
  nothing. Touch doesn't drag: it scrolls.
- A right click, the menu key, and Shift+F10 open the menu of the Buttons page
  (`web/buttons/spotmenu.js`) with Move up and Move down. Alt with the arrows does
  the same without it. The focus stays on the row, and a screen reader hears its
  new place.
- The window shows the new order at once and saves it with `saveOrder`, one call
  at a time; what is moved meanwhile goes in one next call. The page that is open is
  not drawn again: a list in it that has `data-order` gets its children, each with
  its `data-place`, in the new order. When a save fails, the order that was saved
  last comes back, with a line under the group. The sidebar's width has no such line,
  because a width that is not saved still shows as the user set it.
- A state that comes during a save keeps the order that is being saved. During a drag,
  redraws wait, as they do for the previews.

Commander keeps the order in `settings.toml`: `order` in `[devices]`, and
`profile_order` with the ids of the game profiles, which are their files. `control`
puts the lists of the state in that order; nothing else in Commander reads it.
The page of a device that keeps game profiles itself shows the device's own order (see
`one-profile.md`, "The places on the device's page").
A device or profile without a place comes after the others. The place of one that is
gone is kept, for when it comes back.

### The sidebar, step 7: devices that aren't connected (2026-12-30)

Settings, Devices has the section "Sidebar" with the switch "Show devices that aren't
connected", on by default. Commander keeps it in `settings.toml`
(`show_disconnected_devices`; without the key the devices show), and the `settings`
answer has it as `showDisconnected`. `web/sidebardevices.js` decides which rows show.

- Only a device that isn't connected, with nothing else wrong, loses its row. `kb7Mark` and
  `moduleMark` in `devicemarks.js` say so with `away`, from the state's fields. The device's loop
  tells one that fails from one that isn't there (`Judge.Weigh`), and the state has that as
  `failed` and `unanswered`. A device that
  doesn't respond, is held by another program, has an error, or has firmware that isn't
  supported keeps its row, and so does a KB7 that isn't in use.
- The page that is open keeps its row until another page is opened.
- The focus of a row that goes moves to the next device, else to the one before it, else
  to Settings.
- The rows that show can be moved. The others keep their places, as `saveOrder` gets
  only the rows that show (`listorder.Placed`).
- The window opens on the first page with a row, the KB7's first. Without any it opens on
  Settings, Devices.
- While the KB7's loop starts, the KB7's row stays as it was. When Commander has just
  started, the list is empty and each device comes in when it is found, so no row comes and
  goes.
- Settings, the game profiles' pages and every other list show the devices as before.

## Left open

- From step 7: the Take off question is the dialog's heading and takes
  four lines at the size of a heading. A short heading with the question
  under it needs a text that is not in "Texts".
- From step 7: the small red text of an action that destroys keeps 4 px of
  padding on each side, so where it starts a line (Remove lighting, Delete
  under a button's preview) its text stands 4 px in from the column.
  Taking the padding off narrows the gap to its neighbors in a row.
- From step 7: a slider (Brightness, Maximum log size) starts 2 px in from
  its column, the browser's margin of a range.
- From step 7: the game profile pages, New and the dialogs were rendered,
  not yet used in a test build.
- From step 7: at 1600 px these tabs use 760 px and leave the rest of the
  width empty, as before. Using it needs cards beside each other, which
  none of them has the content for (see step 7).
- From step 7: the questions of the Defaults tabs stay boxes in their
  card. The delete of a game profile is a dialog over the page; whether
  these follow is a choice of its own. Settled: they open as a dialog
  over the window now.
- From step 7: while the G703's settings cannot be read, the Sensitivity tab
  shows nothing under the line that says so; before, it showed an empty
  card.
- From step 7: the pages were rendered, not yet used in a test build.

- From step 6: at 1150 x 1060 the Settings page scrolls by 74 px with a
  battery shown, three devices and two plugins; the Files card is the part
  under the fold. Fitting it needs one row less: two short cards under
  each other in one column, which takes the focus out of the order of
  reading, or Devices beside Plugins, which leaves Plugins half empty.
- From step 6: the cards of Theme and of Switching game profiles have
  54 px and 44 px of empty room at their foot, as high as their partner.
- From step 6: a plugin's log line wraps in its column, four lines for a
  path of about 130 characters.
- From step 6: the page was rendered, not yet used in a test build.

- From step 3: a choice (Mode, Start, Direction) has no way back to "left
  out" once it is written; picking the default's value has the same
  effect but is written to the file. Before, "Use default" removed it.
- From step 3: the layer's card of a wave scrolls by 37 px at the usual
  size, so Length is half under the fold; a ripple and a status light with
  all their settings scroll, as the design expects.
- From step 3: the page was rendered, not yet used in a test build on a
  real KB7.
- From step 2: the stage is the present drawing. It is 518 px wide at the
  usual size because of its height; a drawing that is less high would
  leave the keyboard larger. The drawings used an invented keyboard.
- From step 2: whether the stage draws what the keyboard shows without
  Commander while "Commander closed" is chosen. That needs
  the still from Commander, a call the window does not have.
- From step 2: the card of Ripple and of Highlight keys is mostly empty.
  A second card needs a heading, a text that is not in "Texts".
- From step 2: the page was rendered, not yet used in a test build on a
  real KB7.
- From step 4: on the Lighting tab the notice strip and the situation
  switch stand above the stage, so the mouse stands 166 px lower there
  than on the Buttons tab (the same size and the same place across).
- From step 4: under the Buttons tab's card the page keeps empty room at
  the usual size, about 420 px; the card is as high as the button's
  controls.
- From step 4: the lines of Wheel click and DPI button run over the right
  button's surface on their way out; they cross no line of the drawing.
- From step 4: under Dimmed and Off the dock does not fill the page's
  height.
- From step 4: with G HUB in charge the Lighting tab scrolls by 33 px at
  the usual size, for the line about G HUB.
- From step 4: the page was rendered, not yet used in a test build on a
  real G703; the keyboard order was checked in the source.
