# The window, redesigned: stage and dock

Status: approved on 2026-12-06, with the texts in "Texts". Nothing is built
yet.

## Intent

The pages of the window grew by addition: each new option was put under the
last one. A page is now a long slab of options that do not hang together,
with one heading level, no fixed place for labels, and a different build of
the same subject on each device. Lighting is the worst of them, and its
Advanced view differs from its Simple view in layout, wording and controls.

The controls themselves (switches, segments, colour swatches, sliders, the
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
   (Mixer, Profile, Screen, Pointer), Defaults last.
3. **Notice strip**, only when there is something to tell (the Logitech
   service, a device another program has in use). One strip, above the
   tools, never between options.
4. **Tools**: on the left the situation switch, on the right the view
   switch (Simple view, Advanced). Always in the same place.
5. **Stage**: the device. It does not scroll. What always applies sits in
   a strip along its lower edge (the KB7's Brightness).
6. **Dock**: cards beside each other, the only part that takes up the
   rest of the height. From left to right: what there is, the choice for
   the one selected, the settings of that choice.
7. **Save bar**, unchanged in what it does.

The stage takes the shape the device has. A wide device (the keyboard,
the DisplayPad's six by two buttons) has the stage on top and the dock
below. A tall one (the KB7's three by four screen buttons) has the stage
on the left and the cards on the right, stacked at the usual width and two
wide in a wide window.

A tab without a device picture (Mixer, Profile, Screen, Defaults, Pointer)
has no stage: it is cards in the same card language, two beside each other
where the content allows.

### The shell

The top bar goes. The helmet and the name stand at the top of the sidebar,
and the status ("Running · StarCitizen", the game profile alone while the
KB7 is not listed) at its foot. The sidebar's three groups and their
texts stay.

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
commit. Everything that helps (Add colour, Record key, Choose symbol,
Rename) is the small button. An action that destroys (Remove lighting,
Delete, Remove of a layer or a key state) is a small red text at the edge
of its card, never a large button among the options.

Both themes keep working; the values above are sizes, not colours.

### Smaller windows

Below the height at which the dock would get under about 300 px, the page
scrolls as a whole, as now, so that nothing becomes unreachable. The
smallest window the pages are drawn for is 900 x 600, the smallest
Commander allows; the measurements are under "As built".

## The pages

### KB7, Lighting, Simple view

- Situation switch: "In use" and "When Commander is not running".
- Stage: the keyboard, with the strip "Brightness" and "Keep the KB7's
  brightness". The brightness is the profile's stored level, which is also
  the level the lighting starts from while Commander runs, so the strip
  shows in both situations.
- Dock, in use:
  - **Lighting**: the four parts as rows, each with its name, a one-line
    summary (colour dots and the effect, the keys, the names of the key
    states) and, for the three extras, its switch. "Remove lighting" at
    the foot of this card.
  - **Effect**: the choices for the selected part as tiles. For Base
    effect: One colour, Wave, Breathing, Off.
  - **The choice's own card**, named after it ("Wave"): its settings and
    nothing else.
- Key states: the middle card is the list of key states with "Add key
  state", the right card the selected one (Name, Key, Where it shows,
  Colour), with Remove in its head. The list scrolls inside its card from
  about five.
- Dock, when Commander is not running: one card with "A still of this
  lighting" or "One colour", and the colour. The cards are as high as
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
  colours, Speed from Slow to Fast, Direction, and "Where it shows" with
  "Pick keys on the picture" and the keys below it or "Everywhere".
- The same words as in Simple view: Colour and Colours; Key for the key
  that flips a state; Highlight keys for the layer that lights keys in one
  colour; "Colour while the state is on".
- Removed: the marks "Required", "Default" and "Use default" beside each
  field and the line of explanation from the lighting engine under each
  field. A layer that lacks a value says so on its row.
- A layer with more settings than the card holds (Key state with Hold,
  Start and Blink; Ripple) scrolls inside its card.

### G703, Lighting

- Notice strip: the Logitech service, with both of its sentences and its
  button.
- Situation switch: "In use" and "While lying still"; beside it, while
  lying still is chosen, "Dimmed", "Lighting of its own", "Off".
- Stage: the mouse with a line from each lamp to a summary (the effect,
  its speed in words, the brightness). A click on a summary or a lamp
  selects that zone.
- Dock: **Effect** for the selected zone, with "Same as the logo" for the
  scroll wheel; **the effect's own card**; **Idle times** with the two
  times and their explanation.
- The line about Windows Dynamic Lighting under the dock.

### Buttons (KB7 and DisplayPad)

- Stage: the grid at about its present size, with the page choice and
  "Pictures: 4 of 15 used" above it, and under it the preview of the
  selected button with "Reset title position", "Copy to...", "Move to..."
  and Delete.
- Cards: **the selected button** (Title, Title size, Font, the look, the
  colour, the symbol), **When tapped** (the steps; the controls for
  moving and removing show on the selected step; the list scrolls inside
  the card from about five steps), **Options** (Hold while touched, Hold
  to confirm, Flips lighting state).
- The pictures on the buttons are drawn by Commander as they are now.

### Settings

The same cards: General, Switching game profiles, Devices, Plugins, Files,
two beside each other where they are short, Files over the full width for
the paths. No text changes.

### The other pages

Mixer, Profile, Screen, Defaults, the G703's Buttons, Pointer and Defaults,
the game profile pages and Updates take the type, spacing, cards and button
ranks. Where their structure would change, a drawing comes first.

## Texts

Every text that is not in this table stays as it is in the window today.

| Where | Text | New or changed |
|---|---|---|
| KB7 Lighting, situation switch | In use | new on the KB7 (the G703 has it) |
| KB7 Lighting, first card | Lighting | new heading |
| KB7 Lighting, summary of Ripple | 1 colour / 3 colours | new |
| KB7 Lighting, summary of Key states | the names, or "6 key states" from four | new |
| KB7 Lighting, summary of a part or layer on all keys | Everywhere | existing word, new place |
| KB7 Lighting, card when Commander is not running | Shows | new heading |
| Advanced, beside Layers | Top first | replaces "The top layer covers the ones below it. Drag a layer, or use Up and Down, to change the order.", which becomes its tooltip |
| Advanced, layer kind | Highlight keys | replaces "Keys in one colour" |
| Advanced, labels | Colour, Colours | replace Color, Colors |
| Advanced, key state | Key | replaces Toggle |
| Advanced, key state | Colour while the state is on | replaces "Colour while on." |
| Advanced, Length of a wave | Short, Long | new ends of the slider |
| Advanced | (removed) Required, Default, Use default | removed |
| Advanced, a layer that lacks a value | Needs a fix | new |
| G703 Lighting, third card | Idle times | new heading |
| Buttons, above the grid | Page | new label |
| Buttons, beside the button's name | Selected button | new |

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
  game profile, a profile of the KB7), Remove (a layer, a key state), and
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

## Left open

- From step 1: on the DisplayPad's Buttons tab the label "Title" stands
  directly over the label "Shows"; step 5 rearranges that panel.
- Whether the stage of the keyboard stays the present drawing at a capped
  size or is redrawn; the drawings used an invented keyboard.
- The G703's stage needs a drawing of the mouse with its two lamps, a new
  element.
