# core-v2026.12.8 — The EN client 9.4.85: To You, My Hero and CG illustrations

Released 2026-12-19 · EN client 9.4.85 (game 9.4.3) · previous: [core-v2026.12.7](core-v2026.12.7.md) · single-player build: v2026.12.8

## The EN client 9.4.85

- The data of the EN client 9.4.85 (2026-12-16; the same game, 9.4.3), and the version pin moves to it: To You, My Hero, the second part of Black Sun, with Le Fantasque, Normandie, Georges Leygues, Clemenceau META, Cassard and Chevalier Paul, the race mini-game, the maps A to D, SP and EX, St. Louis's retrofit, the new skins, gear skins, furniture and Juustagram chats. Every activity type of the event was already handled.
- The table rows come from the client's own tables, read from its bytecode: the public dump of the client's scripts can't rebuild the activity table of this version.
- CG illustrations, a prize type new in 9.4.85 (`DROP_TYPE_CG`, `ship_skin_illustration`): the ones the commander has and the one shown on the main screen come back at login (`SC_11003.illus`), and `CS_11036` keeps the one chosen from the collection (or none). The game's mail and drop windows can't show this prize, so it is never mailed.
- An event shop goods can ask for the ship its event lends to be in the dock (`["npc", activity, 1]`) or not (`0`), as `ActivityCommodity:ShouldShow` does: the gift that makes Le Fantasque one's own sells while she is lent, and Le Fantasque herself once she isn't.
- A ship listed in the game settings' `favorability_special_character` is obtained with its own affinity: Le Fantasque at 81.00. The setting's key carries a zero-width character in the official data; both spellings are read.
- The special formation of a fleet with Le Fantasque afloat ("Dash of Romance", strategy type 11) is accepted without spending anything: it lives in the client's own settings.
- Construction times from the EN wiki for Normandie, Georges Leygues, Clemenceau META and Cassard.

## Security updates

- Built with Go 1.27.5, which fixes four vulnerabilities of the standard library the server could reach (`encoding/json`, `net/http`); the releases are built with the version `go.mod` asks for.
- The admin panel's build tools: `vite` 8.3.7 (its development server, when opened to the network, allowed running code on the machine) and `semver` 6.3.2. Neither is part of the panel the binary carries, nor runs with the server.

## Upgrading

Replace the binary and the `data` folder: the version pin moves to 9.4.85, so the game downloads its new files the next time it opens. The game itself is the same one, 9.4.3, and the database needs no migration.
