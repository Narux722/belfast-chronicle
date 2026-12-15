# Unreleased — Operation Siren from the prologue to the Arbiters

On `core-dev`, not released yet · EN client 9.4.82 (game 9.4.3) · previous: [core-v2026.12.5](core-v2026.12.5.md)

This file becomes the next version's when it is released.

## Operation Siren

- The story goes on past chapters 1, 2 and 3: the event that takes the fleets to the next sector is where they are, not in Liverpool, which they couldn't reach. Chapter 4-3 is in Dakar, and chapter 5's fleets and events are where the official game puts them. Worlds that had stopped go on.
- The fleets come in on a story map by its own cells where official recordings show them, and elsewhere by the nearest cell the story can go on from (on the prologue's Exercise Area, beside the event that opens its wall). On some maps they came in on a part closed off, as 3-6 from 3-5 and 1-2 from zone 44.
- On an Abyssal Zone the fleets come in before its gate, not in a walled-off corner; on a Stronghold, beside its two allied nodes.
- All twelve "Investigate Siren Research Facility" missions can be finished, with their switches, currents, towers, corrosion, pillars, ice, portals and tiles, and their zones secured after them.
- A Stronghold's Blockade Devices go off at the Siren control each one names (80 %, 60 % or 50 %): one of the six layouts could not be finished.
- A Weather Anomaly Node is reconnoitred by moving onto it and goes away: with two in a zone, Auto Search never ended. A whirlwind throws a fleet over what is on the way, and none stays over something a fleet has to reach.
- The Sirens the game shows in their own window keep the health the last battle left them.
- Nothing is left behind a current: a "Pawn" between three islets and a current could not be reached, and its zone was never secured.
- An operation starts with 2,000 Operation Supply Coins (`world_currency_initial_num`), as on the official game's first map; it started with none.
- Only the Arbiters and the Abyssal Sirens give loot for each part of their health they lose. The tutorial's Siren fleet gave an Abyssal Siren's: some 5,000 coins, 90 tokens and plans in one battle; in the official game it gives nothing.
- A mission without a drop table of its own (the story chapters' and the Research Facilities') pays nothing when it is delivered; the rewards it lists are only shown. In the official game the first story mission leaves the coins as they were.
- A resource node gives 20 coins at corrosion 1 (60 before) and 45 at corrosion 2 (80), as the tutorial's hidden node does in the official game. The crates, flotsam and allied fleets of the story and the maps that name no loot table of their own give an Emergency Repair Pack and 1.4 times a node's coins, as the tutorial's crate does (28 coins); they gave a node's coins alone.

## Rewards and missions

- Mystery reward items are opened from every claim, not only missions: the 7-day sign-ins, the points' milestones, the passes, the sign-in calendars, the votes, the Ninjutsu Dojo, the level and META rewards, the mini-games, the guild boss and the boss rushes. They stayed in the bag until the next login.
- An event's EX stage gives no loot and no EXP, as in the official game, where it is a challenge with its own score. The mission for clearing it is as it was.
- An event's list can name a mission the tables don't have: it is no longer handed out, and the game stops warning "Unable to find mission config" on every login.
- The daily list of a mini-event replayed from the gallery (Yamashiro's) moves to its next day as soon as the day's mission is claimed.
- The Depot's easter egg in Veritas Academy gives the toy it finds: without a prize the screen stayed loading for good.

## Resources

- Gold, oil and the Supply Shop Vouchers stop at their top (`max_gold`, `max_oil`, `world_resource_max`) when a reward adds some, as the game does: past the top, the game showed the top and the server kept more. Where a rule raises a top, it is raised on both sides.

## Admin panel and server

- The admin panel can grant the Private Quarters gifts and attach them to a mail.
- Up to 16 idle database connections stay open (2 before): with a hundred clients at once the server goes from some 740 requests a second to 4,200.
- A long test, run only when asked, generates every Operation Siren map with many seeds and looks for badly made ones.

## Upgrading

Replace the binary; the database needs no migration.
