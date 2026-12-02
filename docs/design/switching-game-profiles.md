# Switching game profiles: games, a leading device, a button

Status: approved by the owner on 2026-12-02, texts included. Not built.

## Intent

The active game profile decides what every device shows. Today only a game
starting or ending changes it. Tapping the profile name on the KB7 changes
the KB7's own profile but not the game profile, so the DisplayPad did not
follow (the owner, 2026-12-02). He asked for a setting, a device that leads,
rather than a fixed rule.

## Goals

1. A game that starts or ends switches the game profile, as today.
2. Settings: "Follow the profile of": None (the default, as today) or a
   device that can change its profile itself (today the KB7). When the
   player changes the profile on that device, Commander switches to the game
   profile that uses that device profile, and the other devices follow. A
   device profile that no game profile uses changes nothing else. A game
   that starts later still switches as in 1.
3. A button step "Switch game profile" for any button of any device: the
   game profile it switches to; all devices follow.
4. The DisplayPad row of a game profile page says when Desktop has no
   DisplayPad buttons either.

## Rules

- When several game profiles use the same KB7 profile, the leading device
  picks the one that is listed first in the sidebar.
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
| Game profile page, DisplayPad row, Desktop empty | DisplayPad · Desktop's buttons (Desktop has none yet) |

## Left to the builder

Where the active game profile is kept and how a manual switch reaches the
loops, the setting's storage, and the tests.
