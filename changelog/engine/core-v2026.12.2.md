# core-v2026.12.2 — commissions, shops and rewards as players measured them

Released 2026-12-11 · EN client 9.3.397 (game 9.3.23) · previous: [core-v2026.12.1](core-v2026.12.1.md) · single-player build: v2026.12.2

Where the client's tables give no number, these follow what players measured and published (the community wikis and their data sheets).

## Commissions

- As many teams as the cleared chapters allow: two when they open, a third once 2-4 is cleared and a fourth once 3-4 is (the commander's level used to add teams, up to eight).
- A great success about a third of the time (it was a tenth), but for the night and event commissions, with its special rewards in their counts (Enemy Attack III: 4 Wisdom Cubes); "N+" amounts are drawn up to a third more instead of the minimum.
- One major commission is always offered or running.
- Urgent commissions at the measured chances: 0.5 % on entering a Main Campaign map, 3 % per won battle and 7.5 % per boss, none in chapter 1 (it was 5 % per win).

## Shops and rewards

- The general shop draws ten goods of its list at each refresh, three of them on sale, with an event's gear skin box first; it sold the same ten every time.
- Research Academy projects give what players measured over 56,000 projects: more blueprints in cube projects, 6 to 13 Cognitive Chips per cube, series designs as a chance, catch-up adding 1 to 3 blueprints.
- Daily Raids give their coins by stage and level, and a won raid gives commander EXP.
- The guild's daily supplies give their independent extras (more tokens, Prototype Cores, gems, a gear upgrade part).
- Cargo and elite fleets drop their measured coins; a boss draws from every pool of its stage's award list.
- The new commander's EXP bonus applies in battle: the game showed it, the EXP came without it.

## Operation Siren

- The daily missions come from a weekly deck: each of the 37 once a week, five a day and six at the weekend. Story, research and collection missions already turned in are never given again.
- A handed-over sector gives fewer T4 Random Gear Parts and Coordinate Loggers than fighting there, not none.

## War Archives

- A D map's boss in Clearing Mode gives a clear bonus, as chapters 9 to 16 do.
- An archive entry outside its time window can't be played; a coalition charges its Data Keys.

## Events and the island

- World-Spanning Arclight's Ally Support gauges fill and count for their mission.
- From Zero to Hero's "Blessings Unlocked" counts the temple's blessings.
- DATE A LANE mails its sector rewards when a sector falls; Letters from Valley Hospital drop coins, parts and designs (no source gives these numbers).
- The island's sign-in gives one task a day; its chain tasks count a finished nurture game.
- The two random weekly missions no longer include "Complete 1 Research Project".

## Server

- A frame reader or a timer that panics no longer stops the server; request contents and usernames stay out of the log.
- A reply too large for a frame is refused instead of breaking the connection; a warning when the server listens beyond the loopback.
- No map iteration order reaches the client; dead code removed; protocol tests and a race-detector run with no race found.

## Upgrading

Replace the binary; the database needs no migration.
