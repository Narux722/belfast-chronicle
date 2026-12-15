# core-v2026.12.0 — the first engine release

Released 2026-12-09 · EN client 9.3.397 (game 9.3.23) · built on belfast 3.2.3 · single-player build: v2026.12.0

The first release of the engine of Belfast Chronicle: belfast as the official server behaves for the EN client, built with `-tags core`, without anything of the single-player layer. It gathers the work of 2026-11-29 to 2026-12-09 on top of belfast 3.2.3; what each part does today is in the [consolidated changelog](../../CHANGELOG.md).

## Data

- The content of the EN client 9.3.397: its ships, items, events, shops and maps.
- Tables can be patched from `server/overlay` without touching the shipped data.
- The gateway can hold the client on one version instead of sending it to update (the version pin).

## Campaign maps

- Submarine fleets enter the map, support battles in their hunting range and can be repositioned; in attack mode a submarine moves and torpedoes on its own.
- Ammo supplies and "?" boxes on their cells, the missile strike and air support, fleet strategies and map repairs (one free a day, three more for gems) work as in the game.
- Ambushes follow the game's formula, and enemy air raids can happen instead of one.
- Map enemies drop ships (the boss one on an S rank); stars are judged and shown as in the game; chapters 9 to 16 give their clear bonus.
- Enemy waves arrive as battles are won, with the Siren fleets of event maps; Meowfficers' map skills take effect.
- Campaign battles cost oil; hard maps and SP stages have their daily quota; the first win of the day pays its event bonus; Specialized Cores have their monthly cap.

## Operation Siren

- The story advances chapter by chapter, tutorial included, and its stages survive the monthly reset.
- Zones are laid out as their tables describe, without walling anything in behind islands.
- Obscured Zones (Rally Points, devices, reinforcements), traps (fire, EMP, Maelstrom, cold), Strongholds (layout, allied nodes, one retake), archive and abyssal zones.
- Ports sell their goods, the voucher shop included; fleets heal, submarines follow their order, loot matches what the game shows; zone records and achievements are kept.
- A fleet slides over ice when it steps onto it from the next cell, so the facilities' ice puzzles work.

## Events

- Cruise passes (PT, weekly missions, rewards), event pages (PT rewards, collections, coupons, magazines, sign-ins), level rewards and the research catch-up.
- Event maps pay PT; limited construction banners with their rate-ups, pity exchange and tickets.
- Boss rush events with auto-battle, picture puzzles, event boss battles and boss stages.
- Monopoly boards, Puzzle Connect, Reverse Pac-Man, Zuma and other mini-games; event hubs (buildings, hot springs, the inn, the Mall, the villa, the frontier town, the island camp, the castle, Dreamland, the shrine, the liner); the Wishing Well, votes, event commissions, lent ships, skin stories, red envelopes, lotteries, the Ninjutsu Dojo and Valentine letters.

## Ships, missions and profile

- Affinity follows morale and reaches 200 after an oath; morale recovers while the player is away; chat stickers and sticker albums are earned.
- Random Skin boxes give a skin of their pool; a repeated META ship becomes crystals; META repairs count in its stats.
- Many missions that stayed at 0 advance; daily missions renew at every day change; Mystery reward items are opened when a mission is claimed; Handbook pages unlock.
- Akashi's questline can be played.
- The profile keeps the battle record; the general and faction medals count what the commander does.
- Mail can attach cosmetics; 30-day frames end when they should; a ship an event lends stays out of the archives until it is the commander's own.
- The cruise shop sells the skins of past passes; furniture, META shops and META Showdown follow the client's rules.
- The Extreme Challenge fleets keep their meowfficers; the augment storage expansion can be bought; a fish the Island caught unlocks in its book.
- Urgent commissions appear after won Main Campaign battles, at a 5 % chance (measured rates came in [core-v2026.12.2](core-v2026.12.2.md)).

## Server

- Stopping the server lets the requests being handled finish and leaves the database in one file; `belfast backup` copies the database while it runs; `belfast doctor` checks what the game needs before it is opened.
- `belfast account list|link|unlink` for the client's own login, `belfast hosts` for the game's Android device, `belfast lua-table` to turn a client table into JSON, and `go run ./cmd/boundary`.
- A panic in a request closes that client, not the server; database writers take turns.
- Performance: tables and settings read once, statements prepared once, the archive at login from one read; start-up and logins several times faster.
- The admin panel refuses requests from other hosts and other web pages; the log says why a sortie or a reply was refused.

## Extension points

- Other code can change the server's rules through extension points without editing the engine; `go build -tags core` builds the engine alone.

## Upgrading

A first release: start from [INSTALL.md](https://github.com/Narux722/belfast-chronicle/blob/core-v2026.12.0/INSTALL.md). It adds no database migration to belfast's own.
