# Belfast (engine)

A private server for [Azur Lane](https://en.wikipedia.org/wiki/Azur_Lane), written in Go, that you play **with the official game, exactly as the store gives it**. No file of the game is modified, added or replaced: the device only has to find this server where it looks for the official one.

This branch, `core`, is a whole server: it behaves as the official one does for the EN client 9.4.88, and adds nothing of its own. It is a fork of [catgirl-systems/belfast](https://github.com/catgirl-systems/belfast), on top of upstream commit `8eaa50b8`, under the same license.

| I want to play with… | Branch | How to install it |
|---|---|---|
| **the official game, unmodified** | **`core`** (this one) | [INSTALL.md, step by step](INSTALL.md#with-the-official-client-step-by-step) |
| the events of every year in rotations, with bots for company | [`single-player`](https://github.com/Narux722/belfast-chronicle/tree/single-player), the repository's default: this server plus a layer, and a client pack that changes the game | [its INSTALL-CLIENT.md](https://github.com/Narux722/belfast-chronicle/blob/single-player/INSTALL-CLIENT.md) |

**The version matters.** The data here is the EN client's 9.4.88 (game 9.4.3), the same as the official game's on 2026-12-25. The official one moves on without waiting for it. The server keeps your game on 9.4.88, so everything goes on working, but what a later version added is not here until this branch is raised to it. Events open on their official dates, up to where the calendar of that version goes.

It is checked that way too: an automated player runs the official game's own scripts, as they are published, against this branch, through hundreds of its screens. The only thing the server refuses is a purchase with real money.

- [What the engine does](#what-the-engine-does)
- [Engineering](#engineering)
- [Getting started](#getting-started)
- [How the code is organised](#how-the-code-is-organised)
- [Acknowledgements](#acknowledgements)
- [License](#license)

## What the engine does

Everything below is the official game's behavior, taken from the client's own scripts and tables and, where the client has no answer, from the community wikis. Where no source gives a value the code says so.

### Data and protocol

- The server knows the content of the EN client 9.4.88: its newer ships, items, events, shops and maps (data overlay on top of upstream's 9.3.395 tables).
- Tables can be patched from `data/<region>/server/overlay` and changed by rules (`table_overrides.json`: set or add rows, by id, by key or by condition) without touching the shipped data.
- More than 620 of the 654 requests the client can send are answered; the rest are never sent by this client.

### Server and operations

- Graceful stop: Ctrl-C or a closed console lets the requests in progress finish, tells the clients and leaves the database in a single file.
- `belfast backup --to <dir>` copies the database while the server runs, as one file checked before the command ends, with the server's configuration and its binary.
- `belfast doctor` checks the data, the database, the version pin, the port and, through adb, the game's device (both gateways in its `hosts`, the game installed, the version of its assets).
- `belfast version pin|unpin|official` keeps the client on the version the data matches.
- `belfast account list|link|unlink` manages the client's own username and password login, and can tie a username to an existing commander.
- `belfast hosts status|redirect|release` reads or changes, through adb, where the game's Android device sends the region's gateway and its fallback, keeping a copy of the file first.
- `belfast lua-table <file.lua> <table>` converts a client configuration table from a client dump into the JSON the data uses.
- A failure inside one request closes that client's connection instead of the server, and its transaction is rolled back.
- Request contents and usernames stay out of the log; the server warns when it listens on an address other machines can reach.
- The log says why a sortie, a battle or a reply was refused.
- What a request changes is told to the game at once: nothing waits for the next login, and a midnight, a new season or a new month reach a game left open.
- A request the game repeats after a slow answer or a lost connection is answered and not done twice; a commander plays from one place at a time.
- The admin panel refuses requests from other hosts and from other web pages.
- Names follow the client's own rules.
- Real-money purchases are always refused: the client would otherwise call the store's billing.

### Ships, equipment and fleets

- Affinity follows morale and reaches 200 after an oath; the secretary gains affinity over time; morale recovers every six minutes.
- The skills that raise a type of ship's EXP work; a ship an event lends becomes the commander's own once the event gives her.
- "Automatically Lock New Characters" works.
- Retrofitted ships are accepted in Hard-mode fleets.
- Chat stickers and event sticker albums are earned and shown.
- Avatar and chat frames that last 30 days end when they should.
- Random Skin boxes give a skin of their pool, gems when all are owned; a repeated META ship becomes crystals.
- The augment storage expansion of the gem shop can be bought; an augment reroll can't be kept when none is waiting.
- The Extreme Challenge fleets keep their meowfficers, also when they lead a regular fleet.

### Missions, profile and medals

- Many missions that never advanced now do: stars, levels, affinity, skills, purchases, event counters and points.
- Daily missions renew at every day change; random daily event missions are handed out.
- Mystery reward items open when claimed, and the other prizes an event pays as a virtual item (chat sticker packs, gear skin boxes, random toys) give what they hold; Handbook pages unlock as their tasks are done.
- META Tactical Research missions count.
- Akashi's questline can be played, pawprints included.
- The profile keeps the battle record (sorties, victories, exercises, commissions, highest exercise rank).
- The general medals advance (Naval Service, Naval Devotion, Seaborne Explorer, Rose Vows) and the faction medals count each ship once at its best.
- A ship lent by an event stays out of the archives until it becomes the commander's own.
- The two random weekly missions come from the nine the game draws; the island's chain tasks count a finished nurture game, and its sign-in gives one task a day.

### Shops, commissions, dorm, guild and island

- Shops refresh on their official periods; event items appear in the general shop; the monthly card delivers its daily items.
- The cruise shop sells the ship and gear skins of past passes.
- Commissions run as many teams as the cleared chapters allow (two to four), end in a great success about a third of the time with their special rewards in their counts, and pay their "N+" amounts up to a third more; one major commission is always offered.
- Urgent commissions appear on entering Main Campaign maps, after battles (more after a boss) and after handed-over stages, at the rates players measured.
- The general shop draws ten goods, three of them special, at each refresh.
- Research Academy projects give the blueprints, series designs and chips players measured by kind of project; Daily Raids give their coins and commander EXP.
- Dorm meals give their EXP buff and event dorm bonuses apply.
- Guild operations have their official length, missions that weigh the fleets sent, and a boss with a bar in points; it shows up without restarting the game. Guild supplies are counted as the game does and give their independent extras; the guild shop has its stock within a minute of joining a guild.
- The island's 203 technologies, daily and weekly plans, requests, transport jobs, restaurants, gathering, fishing points, seasonal specialties and Tactical Simulation work; it reports market prices and visiting characters.
- Project Identity (TB, Navi and Lora): their rounds, outings, cards, readings, statuses, Affection and endings.
- Juustagram works whole: posts with their comments, answers and likes, the Port Updates, the private and group chats with their options and red envelopes, and the Private Quarters phone.

### Campaign maps

- Every stage of the campaign, chapters 14 to 16 included, and of the events and War Archives can be won, with its obstacles: night, fog, lighthouses, land bases, portals, ice, seals, harbours, missiles, hazardous zones.
- A battle gives the EXP, coins, ships and Specialized Cores of its stage; hard maps and SP stages have their daily quota; Specialized Cores have their monthly cap; campaign battles cost oil.
- Clearing Mode uses its own enemy layout and air control.
- Submarine fleets enter the map, support battles in their range, can be repositioned and act on their own in attack mode.
- Map repairs, fleet strategies, the missile strike and air support work as in the game.
- Ammo supplies and "?" boxes sit on their cells and can be opened.
- Ambushes and enemy air raids use the game's formula (reconnaissance and air control lower them).
- Common fleets drop ships by their size and rarity, and the boss drops one on an S rank; a boss draws from every pool of its stage; cargo and elite fleets drop their own coins.
- Stars are judged as in the game; chapters 9 to 16 and the War Archives D maps give their clear bonus; enemy waves arrive as battles are won.
- Siren fleets appear on event maps and, with the fleets that go after yours, move; meowfficer map skills take effect.
- The High-Efficiency Combat Logistics Plan doubles EXP and drops.

### Operation Siren

- The story advances chapter by chapter, tutorial included, and survives the monthly reset; a story, research or collection mission is given once, and the dailies come from a weekly deck, each kind once a week.
- Zones never wall in enemies or rewards behind islands, nor leave a device or a node on top of one; weather and fog zones can be secured.
- Archive, abyssal and Obscured zones are playable, with their Rally Points, devices and reinforcements.
- Traps (fire, EMP, Maelstrom, cold) affect the fleet that steps on them; the ice puzzles work.
- Ports sell their goods, a whole basket in one request; Strongholds have their layout, allied nodes and one retake.
- The story, the research facilities and the sectors secured pay what they show; the Sirens of the Abyssal Zones have their weakness; META Coordinates open the Dossier of past seasons.
- Fleets heal, submarines follow their orders, loot matches what the game shows (a handover gives fewer T4 parts and loggers), zone records and achievements are kept.

### Events

- Cruise passes, PT pages, rankings, avatar frames, coupons, magazines, collections and sign-ins work.
- Event maps pay PT, with the first-win-of-the-day bonus, and close with their event.
- Limited construction banners work, with rate-ups, pity exchange and tickets.
- Boss rush events (auto-battle included), event boss battles with their Custom Challenge, boss and EX stages with their records, and picture puzzles are playable.
- The companion ships' Trust, the ships that raise an event's points and the campaigns that run beside the events (3x Core Data, Drop Support, Double XP) work.
- The War Archives keep the progress of each boss rush archive, open each archive only in its time window and charge a coalition's tickets.
- Event hubs and mini-games work: Monopoly boards, Puzzle Connect, Reverse Pac-Man, Zuma, buildings, hot springs, the inn, the Mall, the villa, the frontier town, the island camp, the castle, Dreamland, the shrine and the liner.
- The rounds of an event's minigame give the UR vouchers its exchange page promises.
- Other event pages: Wishing Well, votes, event commissions, lent ships, skin stories, red envelopes, lotteries, the Ninjutsu Dojo and Valentine letters.
- World-Spanning Arclight's support gauges, From Zero to Hero's blessings and DATE A LANE's sector rewards by mail work; Letters from Valley Hospital drops its coins, parts and designs.

## Engineering

### Performance

Measured release against release on the same machine (start-up and requests measured end to end from a test client):

| | before | now |
|---|---|---|
| server start | 3.92 s | 1.24 s |
| login | 137 ms | 94 ms |
| first login after a start | 769 ms | 354 ms |
| granting a reward | 12.5 ms | 2.67 ms |
| moving on a campaign map | 6.43 ms | 0.29 ms |

How: every table is read once at load, with its overlay and its rules applied only to the rows they change; SQL statements are prepared once; the tasks after a request are worked out from one read; transactions take their turn instead of sleeping on the database lock. Benchmarks live next to the code (`go test ./internal/game/ -run '^$' -bench Perf`).

### Resilience

- A panic in a handler is recovered where the client's queue runs it: logged with its stack, it closes that connection and rolls back its transaction; a frame reader or a timer that panics doesn't stop the server either.
- A reply too large for a frame, even compressed, is refused instead of sent with a wrong size; no map iteration order reaches the client.
- A console that stops reading (a click on its window, on Windows) doesn't stop the server: the log gives up on a line after a second and goes on.
- Writers queue for the database instead of waiting on SQLite's sleeps; a turn that never comes is released after five seconds.
- Hot backups and an orderly shutdown keep the database in one consistent file.
- A configuration file with a syntax error or an unknown key leaves only its own feature off, with a line in the log.

### Extending and modding

- **Extension points**: about 200 function variables declared in each package's `motor_ext.go`, holding the official behavior by default. Other code replaces them from an `init()` without editing the engine. This is how the single-player branch plugs in.
- `go build -tags core ./...` builds and tests the engine alone; the test suite runs the same way.
- `go run ./cmd/boundary [--core <ref>]` checks that code built on the extension points stays apart: the engine names no file or identifier of it (not even in a comment), extension points live only in `motor_ext.go` with a comment and a default, and, with `--core`, that a branch meant for the engine alone holds none of it.
- Data overlay and table rules (above) change what the server reads without editing the shipped tables.
- Characterization and oracle tests (`internal/game/*_test.go`) pin the replies to what the client expects; they never touch a real database or the network.

## Getting started

[INSTALL.md](INSTALL.md) has the whole way [with the official client, step by step](INSTALL.md#with-the-official-client-step-by-step), and then each part in depth: building or downloading a binary, starting the server, pointing an emulator or phone at it, the version pin, `doctor`, backups and updating.

This branch, `core`, is the engine as last released (tags `core-vYYYY.MM.N`); engine changes come in through `core-dev`. See [CONTRIBUTING.md](CONTRIBUTING.md) for how a change gets in.

## How the code is organised

- A line changed in one of upstream's files carries a `// motor:` comment that says why, and where the behavior comes from (a client script or table, a wiki page).
- Files added to the engine hold what the client expects and upstream did not answer yet, with the same kind of source in their comments.
- Packages: `connection` (TCP, framing, per-client queue), `packets`, `gateway` (version, login, server list, version pin), `game` (one file per game system), `gamedata` (tables, overlay, rules), `db` (SQLite, migrations, queries), `admin` (back-office and its API).

## Acknowledgements

- [catgirl-systems/belfast](https://github.com/catgirl-systems/belfast): the original server this fork is built on.
- [vermilion10/belfast](https://github.com/vermilion10/belfast): their work pointed us to Akashi's questline (the pawprint task chain).

## License

GNU General Public License v3.0, as upstream. See [LICENSE](LICENSE).

This is an unofficial, fan-made project, not affiliated with or endorsed by the developers or publishers of Azur Lane. The game's names and data belong to their owners. It comes without support or warranty.

Contributions: [CONTRIBUTING.md](CONTRIBUTING.md). Security problems: [SECURITY.md](SECURITY.md).
