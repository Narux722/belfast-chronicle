# Unreleased

On `dev`, not released yet · engine: [unreleased](../engine/unreleased.md) · EN client 9.4.85 (game 9.4.3) · previous: [v2026.12.8](v2026.12.8.md)

This file becomes the next version's when it is released.

## Engine

The fixes of [the engine's unreleased list](../engine/unreleased.md): the reward of Le Fantasque's four hidden paws, a console window that could freeze the whole server, and the UR vouchers of the event minigames.

## Single-player layer

- The buttons of an event's page in a rotation lead to that event: `local_event` now also names its limited construction, so Build opens its own banner instead of the rotation's first one, and the skins an event page offers get the rotation's window, so its Shop button knows the sale is open. The Black Friday page counts down to the end of the rotation.
- The minigame rounds of a rotation give the UR vouchers its open shop takes. Where a rotation mixes the two runs of an event, they gave those of the other run (`r05`, `r08`) or none (`r06`, `r09`).
- Light-Chasing Sea of Stars (`r05`) gets back its five challenge missions and its random daily mission, 50 vouchers and five more a day, which sat in `r11`.

## Client pack

- The dock, the depot and every other list of icons keep their speed during a long session: for each new icon the game measured again all the ones it already had, so an icon of the dock took over half a second after a while. Now 33 to 50 ms, with the same memory limit.
- Gear transformation opens without freezing for half a second.
- The rewards of several sorties appear all at once, from the top, instead of one every 0.15 seconds.
- The pages, buttons and Events cards of every rotation lead to their own event: 56 links of 18 rotations opened another event's construction, shop or page, or said the event had ended. Two events that share a window (`r08`, `r11`) have a card each.
- A bullet without a speed no longer stops a battle, a rare fault of the game itself.

## Upgrading

To be written with the release.
