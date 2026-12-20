# core-v2026.12.9 — Reported fixes: the ships of a stage, the guild shop, a frozen console

Released 2026-12-20 · EN client 9.4.85 (game 9.4.3) · previous: [core-v2026.12.8](core-v2026.12.8.md) · single-player build: v2026.12.9

## Fixes

- The four hidden paws of To You, My Hero (Le Fantasque's Romantic Journey) give their reward, one Guardian's Heart: the page marked it as claimed and nothing arrived.
- A console that stops reading no longer stops the server. On Windows, a click on the console window selects text and freezes whatever the program writes: every request waited for its log line, the game could not reconnect, and not even the orderly stop finished. The log now gives up on a line after a second, goes on to the files and says how many lines the console missed; the server also turns the window's mouse selection off while it runs, and puts it back when it stops.
- The seven rounds of an event's minigame give 15 UR vouchers each, 105 in all, when the event's UR exchange page lists the minigame as one of their sources (To You, My Hero; Alliance Before the Hagiobull): the rounds only gave the prize the client shows for the day.
- Operation Siren: the Transference Device that leads to a Research Facility no longer shows on top of an island. An island is drawn over up to nine cells, and the rock of each kept off a cell something stood on already; only the island's own cell was looked at afterwards. The device of one zone in particular, which always goes to the same cell, was on an island's edge in one map of eleven, and so were some resource nodes and hidden rewards. They now move to the nearest open sea and the island closes behind them. A zone already open is put right the next time the fleets enter it with the mission pending.
- The ships a stage has already dropped stay known after another stage is cleared. The server sent the whole stage list again whenever a sortie won stars, and the game forgets the ships of each stage it is sent and asks for them once a session, so every list went back to unknown until the next login. The game counts those stars itself: the list is no longer sent for them, and the stars a layer gives besides send the won stage alone. Nothing was lost on the server. ([#2](https://github.com/Narux722/belfast-chronicle/issues/2))
- The guild shop has its stock within a minute of creating or joining a guild. Without a guild it is empty, as on the official server, but the game keeps the shop it gets for the whole session, so it stayed empty until the next login. ([#3](https://github.com/Narux722/belfast-chronicle/issues/3))
- The guild's funds log lists its lines in the order things happened. They came in the order they were written, so donations settled together showed their times out of order.

## Server

- A request with task events reads the commander's ships once for the three passes that work progress out from them afterwards (the research catch-up tasks, the tasks whose progress is a state, the META ships' missions); each read the whole dock again. With a real database of 639 ships that part of the request goes from 11.5 to 9.3 ms. What it computes is the same: a test compares the facts and the progress of every task both ways.

## Extension points

- New ones for code built on the engine: what an exercise adds to the season's score (`exerciseDuelExt`), guilds that are not in the database on the join page, in its search and for an application (`guildListExt`, `guildSearchExt`, `guildApplyExt`), and the ships that members who are no commanders lend for the guild's boss, with their recommendation (`guildAssaultFleetsExt`, `guildSupportShipExt`, `guildRecommendedExt`, `guildRecommendExt`). Without such code the answers are the same as before.

## Upgrading

Replace the binary. The `data` folder doesn't change for the engine, the version pin stays at 9.4.85 and the database needs no migration.
