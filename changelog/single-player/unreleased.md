# Unreleased

On `dev`, not released yet · engine: [unreleased](../engine/unreleased.md) · EN client 9.4.82 (game 9.4.3) · previous: [v2026.12.6](v2026.12.6.md)

This file becomes the next version's when it is released.

## Engine

The engine on `core-dev` ([its changelog](../engine/unreleased.md)): Operation Siren played from the prologue to the Arbiters (the story goes past each chapter, the twelve Research Facilities can be finished, Abyssal Zones and Strongholds are entered where the official game puts the fleets, one Stronghold layout could not be finished); every Mystery prize opened when claimed; an event's EX stage without loot or EXP, as in the official game; missions the tables don't have no longer handed out; the Depot's easter egg; the Private Quarters gifts in the admin panel; more database connections kept open; gold, oil and the vouchers stopping at their top as the game does; an operation starting with its 2,000 coins; no Abyssal loot for the tutorial's Siren fleet; Operation Siren's story missions paying nothing, as in the official game, and its corrosion 1 and 2 nodes and story crates paying what the official game's tutorial does.

## Single-player layer

- `$ day` renews everything again: the clock moves a whole day, and what the database keeps with a time (the 7-day sign-ins, the raids, the donations, what was under way) moves a day back with it, in one transaction with the clock file. Since 2026-12-07 the date moved but those moments stayed, so the sign-ins couldn't be claimed.
- The island's last season of the client (V, Winter Wanderlust) stays open past 2027-02-01, with its shops, goods and tasks: the client has no later one.
- The reward packs the game shows list their rewards without drawing them.
- The event PT of the maps (`event_pt.json`'s formula) is also paid on the events whose points are an item, as the Tempesta events' coins: their maps only gave the official boss rows times `table_multiplier`.
- Four event rows of the rotations put right.

## Client pack (not released yet)

Fixes for the screens of past events that fail on the EN client 9.4.82, found by playing all 17 rotations automatically:

- Mini-games that stopped on starting: the volleyball of `h03`, the music games of `r10` and `r12`, the island tower of `r03`, the third map of the tower climbing of `h02`, the castle game of `r03` (its two screens, from an official list), the block game's battle aids of `h04` (an official atlas the client dropped).
- Screens that froze the game or didn't open: the pirates' shipyard of `r04`, the ghost story button of `r07`, the card battles of `r03`, leaving the New Year dinner of `r02` after cooking, the collab story page of `r10`, the Ryza points page of `r02`, the fireworks page's back button of `r11`, a window left on top after the skins of `r09`, the dice of the second Monopoly of `r01`, the event shop of `h01` (its painting).
- The skin coupon shop of September 2022 leaves `r01`: its coupons were a kind the client no longer has, and its screen never opened.
- Animated characters in the old format (Spine 3.8: the castle, the race and the cakes) converted to the one the client reads, and the glows that showed as white squares fixed.
- The four Bulins of April Fools' Day and the envelope screen of Vacation Resort (`r02`) show; the two repairs of v2026.12.6 that made things worse are taken out.
- Buttons that went nowhere: "fight" on a page of 2022-08, the Handbook's "Clear stage 9-4", tapping some reward icons.
- The Springtide Inn Online entry opens its own plaza, and the screens without music have theirs.

## Upgrading

To be written with the release.
