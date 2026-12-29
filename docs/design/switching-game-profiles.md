# Switching game profiles: games, a leading device, a button

Status: approved on 2026-12-02, texts included. Built.

## Intent

The active game profile decides what every device shows. Today only a game
starting or ending changes it. Tapping the profile name on the KB7 changes
the KB7's own profile but not the game profile, so the DisplayPad did not
follow (seen on 2026-12-02). Decided: a setting, a device that leads,
rather than a fixed rule.

## Goals

1. A game that starts or ends switches the game profile, as today.
2. Settings: "Follow the profile of": None (the default, as today) or a
   device that can change its profile itself (today the KB7). When the
   user changes the profile on that device, Commander switches to the game
   profile that uses that device profile, and the other devices follow. A
   device profile that no game profile uses changes nothing else. A game
   that starts later still switches as in 1.
3. A button step "Switch game profile" for any button of any device: the
   game profile it switches to; all devices follow.
4. The DisplayPad row of a game profile page says when Desktop has no
   DisplayPad buttons either.

## Rules

- When several game profiles use the same KB7 profile, the leading device
  picks the one with the lowest `order` in its file, whatever order the user
  gave the sidebar.
- A switch made by the leading device or by a button holds until a game
  starts or ends, or another switch is made.
- The KB7 is not sent a switch it made itself.

## Texts (approved)

| Place | Text |
|---|---|
| Settings heading | Switching game profiles |
| Choice | Follow the profile of: None, KB7 |
| Explanation | When you change the profile on the KB7 itself, Commander switches to the game profile that uses it, and the other devices follow. |
| New step | Switch game profile |
| Step field | Game profile |
| Game profile page, DisplayPad row, Desktop empty | DisplayPad · Uses Desktop's buttons (none yet) |

## Open for the implementation

Where the active game profile is kept and how a manual switch reaches the
loops, the setting's storage, and the tests.

## As built

- A switch by hand (from the leading device or a button) is kept in one
  `gameswitch.Switch` for the whole of Commander, shared by the KB7's loop
  and the DisplayPad's loop; a loop started anew after a reload or a save
  does not end it. Each loop asks it which game profile is active, and is
  told at once when a switch is made or ends. Without a switch the loops
  decide as before, from the games that run.
- A switch holds until a game starts or ends, or another switch is made.
  Both loops tell the Switch which games' programs run at every poll; the
  first to see a game start or end ends the switch. The other loop then
  checks the running programs itself before it follows, so no device shows
  Desktop for a moment before the game that started. A program seen for the
  first time, such as that of a game profile added since, ends nothing.
- The Switch also keeps the order in which the games started, for both loops.
  So a save, which starts the KB7's loop anew, doesn't change which game is
  the last one, and the KB7 and the DisplayPad go by the same order.
- The setting is kept with Commander's other settings, as `follow = "none"`
  or `follow = "kb7"` in `%APPDATA%\Commander\settings.toml`; without the
  key it is None. A change in Settings takes effect at once.
- Following the KB7: a profile change the KB7 reports (`03 00 01 <slot>`)
  for another profile than the one Commander has it on is the user's
  choice; Commander's own switches take their notification while they wait
  for it, and a late one for the active profile is not a choice. The game
  profile that uses that profile is Desktop when Desktop's profile is it,
  else the first game profile by the `order` in the files. The KB7 is sent
  nothing for it. A profile no game profile uses leaves the game profile
  as it is, and the KB7 on the chosen profile until a game starts or ends.
- The step "Switch game profile" is `game <name>` in a layout file, with
  the game profile's name as the sidebar shows it (`Desktop` for Desktop;
  not case sensitive, Desktop first when two match). It works on the
  buttons of every device and whatever device is followed. The KB7 goes to
  the profile the game profile uses, unless it is on it already; for a game
  profile that leaves the KB7 alone ("(don't switch)") the running games
  decide the KB7's profile, as while that game runs. A name that no game
  profile has (renamed or deleted since) is logged once and changes
  nothing; the Buttons page keeps it in the list under that name until
  another is picked. In the popup the step's one field is a list of the
  game profiles in the sidebar's order, Desktop first, and a new step starts
  on Desktop. `kb7screen run` has no game profiles to share: there the
  step is logged as not available.
- The DisplayPad row of a game profile page says
  "DisplayPad · Desktop's buttons (Desktop has none yet)" while neither
  that game profile nor Desktop has DisplayPad buttons (the `gameProfile`
  answer's `displaypad` is `desktop-none`).
- In Settings the section "Switching game profiles" is the one card of the
  tab Game profiles, between the tabs Devices and Plugins: the label "Follow the profile of", the choices None and
  KB7 in the Theme section's style, and the explanation under them. A save
  that fails shows "Could not save" with the reason, as the other settings
  do.
