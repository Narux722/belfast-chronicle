# Changelog

What this fork adds to the server, in terms of the game, with a dated timeline at the head of each part. The engine part is the official behavior the EN client 9.4.88 expects. On the single-player branches a second part lists the layer: optional conveniences, each with its own switch in `data/<region>/server`.

This file says what the server does today, by subject. What each release changed, one file per version, is in [`changelog/engine/`](changelog/engine/README.md).

## Engine

### Timeline

- **2026-12-26** ([`core-v2026.12.11`](changelog/engine/core-v2026.12.11.md)) — Chapters 14 to 16 and dozens of event and SP stages that couldn't be won have their enemies, their obstacles and their boss. What the server gives, spends or renews shows in the game as it happens instead of at the next login, and a request the game repeats after a lost connection isn't done twice. A battle gives the official game's EXP (it gave twice as much), coins, ships and Specialized Cores. The island's technologies, requests, daily plan, fishing and restaurants work whole; Lora's and Navi's rounds, outings and endings too. The guild operations have their length, their missions' efficiency and their boss's bar; Operation Siren's story, META coordinates and Cores are paid. Daily missions already claimed no longer come back after logging in again. The data of the EN client 9.4.88 (the same game, 9.4.3; the version pin moves to it).
- **2026-12-20** ([`core-v2026.12.10`](changelog/engine/core-v2026.12.10.md)) — An extension point that runs after a commander is sent its exercise season.
- **2026-12-20** ([`core-v2026.12.9`](changelog/engine/core-v2026.12.9.md)) — Fixes players reported. The ships a stage has dropped stay known after another is cleared; the guild shop has its stock within a minute of joining a guild; a click on the server's window no longer freezes it. The rounds of an event's minigame give the UR vouchers its exchange page promises, Le Fantasque's four hidden paws give their reward, no Operation Siren device or node is left on top of an island, and the guild's funds log goes in order. A request with task events reads the dock once. New extension points for exercises and guilds.
- **2026-12-19** ([`core-v2026.12.8`](changelog/engine/core-v2026.12.8.md)) — The data of the EN client 9.4.85 (the same game, 9.4.3; the version pin moves to it) with its event, To You, My Hero: Le Fantasque, Normandie, Georges Leygues, Clemenceau META, Cassard and Chevalier Paul, the race mini-game and the maps A to D, SP and EX. CG illustrations, a new kind of prize: kept, shown on the main screen and sent back at login. An event shop goods can ask for the ship the event lends to be in the dock, or not. Ships the game settings list start with their own affinity (Le Fantasque at 81). Construction times for the event's four buildable ships. Security updates: Go 1.27.5 and the admin panel's build tools.
- **2026-12-15** ([`core-v2026.12.7`](changelog/engine/core-v2026.12.7.md)) — Operation Siren from the prologue to the Arbiters: the story goes past each chapter, the twelve Research Facilities can be finished, the fleets come in where the story goes on, Abyssal Zones by their gate and Strongholds by their allied nodes. Every Mystery prize is opened when claimed, an event's EX stage gives nothing, as in the official game, and a mission the tables don't have is no longer handed out. Gold, oil and the vouchers stop at their top as the game does, an operation starts with its 2,000 coins, and the tutorial's Siren fleet no longer gives an Abyssal Siren's loot. Operation Siren's story missions pay nothing and its corrosion 1 and 2 nodes and story crates pay what the official game's tutorial does.
- **2026-12-13** ([`core-v2026.12.5`](changelog/engine/core-v2026.12.5.md)) — Juustagram: the 663 posts the client keeps have the comments the commander can pick and the girls' answers, the answers to the newer posts are written when their time comes, the four posts nobody captured are there, and the chats' red envelopes give their coins.
- **2026-12-12** ([`core-v2026.12.4`](changelog/engine/core-v2026.12.4.md)) — The missions that ask for a total of an event's points work in the two events that keep that total in their ranking alone (the Investigation Funds of A Slightly Paranormal State of Affairs, the mini-game of Dangerous Inventions Incoming!): the game showed them done and their claim was refused. An extension point lets a build open Clearing Mode on stages not cleared yet.
- **2026-12-12** ([`core-v2026.12.3`](changelog/engine/core-v2026.12.3.md)) — The data of the EN client 9.4.82 (APK 9.4.3; the version pin moves to it), with what 9.3.400 brought on 2026-12-03: Le Terrible META and its skins, the new augments, skins and gear, the new mission and activity rows. Operation Siren's port shops buy a whole basket in one request, as the new client asks; a gallery picture can be a drop and unlocks in the gallery. Every prize an event pays as a virtual item is one the client can take: the Mystery items are drawn, and the chat sticker packs, gear skin boxes and Luxury Bay's Random Manjuu give what they hold. The medal of an event's sticker album counts its stickers.
- **2026-12-11** ([`core-v2026.12.2`](changelog/engine/core-v2026.12.2.md)) — Commissions: teams by the cleared chapters, a great success a third of the time with its rewards in their counts, urgent ones at the measured rates. The general shop draws its stock at each refresh. Research Academy, Daily Raids (coins and commander EXP), guild supplies, battle coins and Operation Siren's dailies (a weekly deck; story missions given once) follow what players measured. War Archives D maps give their clear bonus and each archive keeps its time window; coalition tickets are charged. The island's chain tasks and sign-in, From Zero to Hero's blessings, World-Spanning Arclight's support gauges, DATE A LANE's sector mail, Valley Hospital's drops. A boss draws from every pool of its stage; the new commander's EXP bonus; one major commission always offered. The server stays up when a frame reader or a timer panics, keeps request contents out of the log, refuses a frame too large and warns when it listens beyond the loopback; no map order reaches the client; protocol tests.
- **2026-12-10** ([`core-v2026.12.1`](changelog/engine/core-v2026.12.1.md)) — The client's own login keeps passwords as a salted, slow hash; numbers read from tables are checked to fit before they are narrowed; the admin panel no longer pulls an old `gh-pages` (and its `glob`) through one of its libraries.
- **2026-12-09** ([`core-v2026.12.0`](changelog/engine/core-v2026.12.0.md)) — Performance pass (start-up, logins and rewards several times faster; prepared statements; tables read once), a panic in a handler no longer stops the server, database writers take turns. Extreme Challenge fleets keep their meowfficers, the augment storage expansion, the Island's fish book, urgent commissions. `belfast hosts` and `belfast lua-table`, and `cmd/boundary` to keep code built on the extension points apart. Furniture, META shop and META Showdown rules checked against the client.
- **2026-12-08** — Orderly shutdown, hot backups, `doctor` and the client's own login accounts. The profile's battle record, the general and faction medals, Akashi's questline, the War Archives boss rush progress, mail with cosmetics, 30-day frames, lent ships kept out of the archives, the cruise shop.
- **2026-12-07** — Extension points: the engine builds and tests alone (`-tags core`). Operation Siren zone structures no longer wall anything in.
- **2026-12-05** — Operation Siren: traps, reinforcements, Obscured zones, Strongholds. Stickers, affinity and morale as the game has them, enemy waves and Siren fleets on maps.
- **2026-12-04** — Event hubs and mini-games of past events (shrine, liner, villa, frontier town, island camp, castle, Zuma, Dreamland…), event boss battles, dorm meal buffs.
- **2026-12-02** — The engine checked against the client: campaign oil, daily quotas, first-win bonus, Specialized Core cap. The campaign map: submarines, boxes, ambushes, air raids, strategies, repairs, map drops, clear bonus. Monopoly, the Wishing Well and other event types.
- **2026-12-01** — Every change of this fork marked in the code, the single-player conveniences moved out of the engine, characterization tests.
- **2026-11-29** — The data of the EN client 9.3.397, the version pin, cruise passes, event pages, level rewards, the research catch-up, boss rush events, picture puzzles and many missions that never advanced.

### Data

- The server knows the content of the EN client 9.4.88: its newer ships, items, events, shops and maps (9.4.85 until 2026-12-25, 9.4.82 until 2026-12-19, 9.3.397 until 2026-12-12).
- Tables can be patched from `server/overlay` without touching the shipped data.
- Construction times from the EN wiki for the μ ships of Heart-Linking Harmony (Boise, Formidable, Noshiro, Kongou, Prinz Eugen) and for the ships of To You, My Hero (Normandie, Georges Leygues, Clemenceau META, Cassard), and the right times for Kasumi (Venus Vacation) and Fubuki (Senran Kagura), which had their namesake destroyers'.

### Server

- What a request changes is told to the game in its answer or right after it, whatever the claim: nothing waits for the next login. A midnight, a new Exercise season, a new month or a new day of the island reach a game left open.
- A request the game sends again, because an answer was slow or the connection broke before it, is answered and not done twice.
- Gold, oil and the Supply Shop Vouchers stop at their top when a reward adds some, as the game does (`Player:addResources`): past the top, the game showed the top and the server kept more.
- A message too large for a frame even compressed is refused with an error instead of being sent with a wrong size, which broke the connection.
- Names follow the client's own rule (spaces allowed, minimum and maximum width).
- Retrofitted ships are accepted in Hard-mode fleets.
- The log says why a sortie or a reply was refused.
- The admin panel refuses requests from other hosts and other web pages.
- The client's own login keeps each password as a salted PBKDF2-SHA256 hash instead of a plain SHA-256; an account made before still logs in, and that login moves it to the new hash.
- A mail can attach avatar frames, chat frames, wallpapers, combat UIs and chat stickers: one sent with any of them was refused.
- The admin panel can grant the gifts of the Private Quarters and attach them to a mail: they were in none of its lists, and one sent by hand was refused.
- The gateway can hold the client on a version instead of sending it to update.
- Up to 16 idle database connections stay open (2 before): with many clients at once nearly every query opened its own again. A hundred clients go from some 740 requests a second to 4,200.
- Stopping the server (Ctrl-C, a closed console) lets the requests being handled finish, tells the clients and leaves the database in one file.
- `belfast backup --to <dir>` copies the database while the server runs, into one file checked before the command ends, with the server's config files and its binary.
- `belfast doctor` checks what has to be in place before the game is opened: the data and the database, the version pin, the port and, with adb, the game's device (its hosts file, the game installed and the version of its assets).
- A console that stops reading doesn't stop the server: the log gives up on a line after a second, goes on to the files and says how many lines the console missed. On Windows the window's mouse selection, which froze everything at a click, is off while the server runs.
- A failure in the middle of one request (a panic in its handler) closes that client's connection, which can come back, instead of stopping the server, and its transaction is undone instead of staying open.
- A failure while reading a client's frames closes that client instead of stopping the server, and so does one in the auction's or the play room's timers, or in the admin panel's opening of an asset bundle or its asset-hash fetch: it is logged, the lock it held is released and everything else goes on.
- The log never carries what a request held: one that can't be read is logged by its id and size (a login carries a password), and the client's own login names an account by its id, never by its username. `belfast hosts` refuses a `--target` that is not an IP address before touching the device, since it goes into a command run as root there.
- `belfast account list|link|unlink` manages the accounts of the client's own login (its username and password panel): `link` makes a username log into a commander that already exists, whatever account it was made with.
- A commander plays from one place at a time: logging in from another device, as a guest or with a username tied to the same commander, closes the session it had, which the game shows as "logged in on another device".
- `belfast hosts status|redirect|release` reads or changes, through adb, where the game's Android device sends the gateway and its fallback (both must reach the server, or the game updates itself from the official one), keeping a copy of the device's file first.
- `belfast lua-table <file.lua> <table>` turns a client configuration table, as a client dump has it, into the JSON the data uses.
- `go run ./cmd/boundary` checks that the engine names nothing of the code built on its extension points, that the points live in `motor_ext.go` with a comment and a default, and, with `--core <ref>`, that a branch meant for the engine alone holds none of that code.

### Ships and equipment

- A ship listed in the game settings' `favorability_special_character` is obtained with its own affinity instead of 50.00: Le Fantasque, the ship To You, My Hero lends from its first day, at 81.00.
- Research Academy projects give what players measured over 56,000 projects instead of amounts guessed from their time: the cube projects give more blueprints (an H-0.5 about 6) and 6 to 13 Cognitive Chips per cube, the targeted ones up to 9 of their ship, the others far fewer; the series' research designs are a chance (2 % to 34 %) instead of one every time; a random blueprint is three times as likely a priority ship's as a decisive one's; catch-up adds 1 to 3 blueprints; a purple project's random T2 design can be Super Rare.
- Affinity follows morale and reaches 200 after an oath: 3 to 9 hundredths a won battle and twice as much for the MVP; the secretary gains affinity over time, also while playing.
- Morale recovers every six minutes, whether the player is there or not.
- The skills that give EXP (First-Generation Carrier, Prototype Destroyer...) raise the EXP of their type of ship in the fleet.
- A ship an event lends becomes the commander's once the event gives her, with everything put into her; until then she leaves when the event ends.
- "Automatically Lock New Characters" works.
- Chat stickers and event sticker albums are earned and shown.
- The avatar and chat frames that last 30 days (Returnee, Leader) end when they should, and getting one again adds to its time; they were kept for good.
- Random Skin boxes give a skin of their pool, gems when all are owned.
- A repeated META ship becomes crystals.
- A META ship's repairs and the repair milestones it reached add to its stats as the game shows them; on the map its evasion against ambushes counts them.
- A META ship studies only in its Tactical Research: an ordinary Tactical Class lesson for one is refused before a book is spent, and Tactical Research no longer switches to a skill already at its max level.
- The Extreme Challenge fleets keep their meowfficers: a meowfficer already in a regular fleet was refused there.
- The gem shop's augment storage expansion can be bought and is kept; the storage always had its starting size.
- Keeping an augment reroll when none is waiting is refused instead of zeroing the augment's attributes.

### Dorm

- Dorm meals (Naval Curry, Royal Gourmet, Full Course) give their EXP buff, and event dorm bonuses apply.
- The furniture shop sells a piece up to its own limit less the copies owned, and an event piece only once one is owned, as the shop shows them.

### Missions

- The two random weekly missions no longer include "Complete 1 Research Project", which isn't among the nine the official game draws.
- A daily mission already claimed stays claimed after logging in again.
- Many missions that stayed at 0 now advance: stars, levels, affinity, skills, purchases, event counters, the points of an event that only its ranking counts.
- Daily missions renew at every day change.
- Random daily event missions are handed out.
- Mystery reward items are opened when claimed. So are, since 2026-12-14, the ones that come from outside the missions (the 7-day sign-ins, the points' milestones, the cruise and Black Friday passes, the sign-in calendars, the votes, the Ninjutsu Dojo, the commander's level and META rewards, the minigames, the guild boss and the boss rushes): they stayed in the bag without a use until the next entry.
- The daily mission list of a mini-event replayed from the gallery (Yamashiro's) moves on to its next day as soon as the day's mission is claimed; the page stayed on the claimed one until the next entry.
- Handbook pages unlock as their tasks are done.
- META Tactical Research missions count.
- Akashi's questline can be played: thirty taps on her in the shop start it, its twenty tasks follow one another (the daily mission claimed fourteen times, the tech packs opened, the gear crafted) and the eleven pawprints hidden in the screens can be found.
- An event's list can name a mission the tables don't have: it is no longer handed out, and the game stops warning of it ("Unable to find mission config") on every entry.

### Profile and medals

- The profile keeps the commander's battle record: sorties and victories, exercises and exercises won, commissions completed and the highest exercise rank reached.
- The Naval Service Medal (victories), the Naval Devotion Medal (daily missions), the Seaborne Explorer Medal (Super Rare ships dropped by a stage) and the Rose Vows Award (ships at 100 affinity) advance.
- The faction medals count each ship once, at the best level and affinity it ever had, retired ships included, and their 2 million EXP is earned in battle for each tier.
- A ship an event lends stays out of the archives, and out of the medals and the Fleet Technology points counted from them, until it becomes the commander's own.
- CG illustrations (a prize type of clients from 9.4.85 on, `ship_skin_illustration`): the ones the commander has and the one shown on the main screen instead of the secretary come back at login, and choosing one (or none) from the collection is kept. The game's mail and drop windows can't show this prize, so it is stored directly.

### Shops

- The general shop draws its stock: ten goods of its list (gear boxes, parts, food, skill books, cubes, Quick Finishers), three of them on sale, new at each refresh and after each manual refresh, with an event's gear skin box first. It used to sell the same ten goods every time.
- Shops refresh on their official periods.
- An event shop goods can ask for the ship its event lends to be in the dock (`["npc", activity, 1]`) or not (`0`), as the client shows it: in To You, My Hero, the gift that makes Le Fantasque one's own sells while she is lent, and Le Fantasque herself once she isn't.
- Event items appear in the general shop and can be bought.
- The monthly card delivers its daily items.
- The cruise shop of the pass screen sells: the ship skins and the gear skins of past passes, for gems, up to what the commander may own of each and four gear skins a month.
- Event and META shops sell a META ship's crystals up to what it still lacks for its last Somatic Activation; in the shops that convert, the copies beyond that become the common META material, as the purchase warning says. Goods that need a stage cleared open once it is.
- Mail with gold or oil for the mail storage, sent by the server, respects the storage's capacity.
- A cruise pass week opens at the pass's start hour, as the pass screen counts it, not at the server's midnight of that Monday.

### Commissions, guild and island

- The guild's daily supplies give, besides the 30 Guild Tokens and each on its own, 10 more tokens at 40 % and at 10 %, 10 Prototype Cores at 5 %, a few gems at 0.2 % and a Prototype Gear Upgrade Part at 0.1 % (it was only the cores, at 5 %).
- Commissions end in a great success about a third of the time (it was a tenth), but the night and event ones; the great success rewards come in their counts (Enemy Attack III: 4 Wisdom Cubes); "3000+" coins and the like are drawn up to a third more instead of the minimum.
- Urgent commissions appear, each for its time limit, with the chances players measured: 0.5 % on entering a Main Campaign map, 3 % per won battle and 7.5 % per boss, none in chapter 1; a stage handed over with a permit may offer one too.
- The island's "Get Ready for Island Planner" sign-in gives one of its seven tasks a day, as a seven-day sign-in does, instead of all seven at once.
- The hidden tasks that start the island's TB, Navi and Lora chains ("Finish the character's growth process 1 time") count a finished nurture game, also one finished before.
- Commissions run as many at once as the official game allows: two when they open, a third once 2-4 is cleared and a fourth once 3-4 is. The commander's level used to add teams, up to eight.
- A major commission is always offered or running, as in the game: a new account's first draw could hold none, and then the player never saw one.
- The guild operations are as long as in the official game: 5, 7, 8 and 10 missions before the boss. A mission weighs the fleets sent, with their gear, affinity and the ships it recommends, ends sooner the more ships there are, and its nodes are drawn with a better chance for a bigger guild.
- The boss of an operation has a bar in points by the members who took part, 700 each in the fourth operation, and a battle takes 150 to 301 off it. It shows up without restarting the game.
- Guild supplies are counted as the game does.
- The guild shop is empty outside a guild, as on the official server, and has its stock within a minute of creating or joining one. The guild's funds log lists its lines in the order things happened.
- The 203 Island Technologies give what they say: slots, fields, recipes, restaurants, transport jobs, rods.
- The island's daily plan has seven tasks and the weekly one five. Requests, transport jobs, restaurants, the mine, the woods, the seasonal specialties and each fishing point follow what recordings of the official game and the wikis show.
- The Tactical Simulation's tavern works, two commanders at the same table included.
- The island reports market prices and visiting characters while the player is there.
- A fish the Island caught can be unlocked in its illustrated book, as the client marks it; the server asked for the book condition too and refused it.
- The Island's wild resources keep a visitor's mark when the island is loaded again, as the mark's push sent it.

### Campaign maps

- An event's EX stage gives no loot and no EXP, as in the official game, where it is a challenge with its own score: it gave a boss's Specialized Core, coins and commander EXP. The mission for clearing it (500 Cognitive Chips) is as it was.
- Every campaign battle gives the EXP the wikis list for its stage; the Double XP event for new commanders doubles it once.
- A common fleet gives 14 to 21 coins by its size, an elite 25 and the flagship 65; a cargo fleet, 35 to 42. Common fleets drop ships too, about one time in three to three in four by their size, drawn by rarity.
- Specialized Cores come 1 to 11 a boss by chapter, 5 to 10 in Hard Mode and 2 to 10 in the events' stages. The 3x Core Data and Drop Support campaigns work while they are open.
- Every stage of chapters 14 to 16 can be won, with its night, fog, lighthouses, land bases and bosses that come one after another; so can the events' SP stages.
- The obstacles of the event maps work: portals, ice, seals, walls that change, harbours to defend, missiles, hazardous zones and Siren jamming. Enemy and Siren fleets that go after yours move on the first clear.
- Daily Raids give their coins (the client only names them, "Few" to "Numerous"): about 800 to 1300 in Escort, Advance and Fierce Assault by level, 100 to 350 in Supply Line Disruption, 300 and 350 in Tactical Training, 170 and 350 in Module Development, Quick Battles included. A won raid gives commander EXP, as a campaign battle of the stage.
- A War Archives D map's boss in Clearing Mode gives a clear bonus, as chapters 9 to 16 do: 600–700 coins on the first D map, 900–1000 on the second and 1050–1150 on the third, with 3 to 7, 8 or 9 T2 and T3 upgrade parts.
- Hard maps and SP stages have their daily quota.
- Campaign battles cost oil.
- The new commander's EXP bonus (+100 % of ships' and commander's EXP below level 80 or 100, while its activity runs) applies in normal, hard, event and War Archives stages and in daily raids: the game showed it in the battle result, but the EXP came without it.
- Event maps close with their event.
- A boss draws from every pool of its stage's award list, by what the pool holds, instead of one tech pack pool and one other: one tech pack and three gear parts as before; on Hard stages two retrofit blueprints on an S clear, the chapter's Core Data (4 in the first Hard chapter, 8 in the second and 2 more a chapter, 32 in the fourteenth) and its META material; gear designs one boss in four and one draw from any other pool, such as an event's gear skin boxes (no source gives these two rates).
- Specialized Cores have their monthly cap.
- Clearing Mode uses its own enemy layout and air control.
- Submarine fleets enter the map, support battles within their hunting range and can be repositioned.
- In attack mode a submarine moves and torpedoes on its own.
- Map repairs heal one ship: one free a day, three more for gems.
- Fleet strategies are counted and used as in the game.
- The High-Efficiency Combat Logistics Plan doubles EXP and drops.
- The missile strategy and air support work on the map.
- Ammo supplies and "?" boxes appear on their map cells and can be opened.
- Ambushes use the game's formula: reconnaissance and air control lower them.
- Enemy air raids can happen instead of an ambush.
- Map enemies can drop ships; the boss drops one on an S rank.
- Map stars are judged and shown as in the game. The ships a stage has dropped stay known for the session, whatever other stages are cleared.
- Chapters 9 to 16 give their clear bonus.
- Enemy waves arrive as battles are won.
- Siren fleets appear on event maps, chase the fleet and count for the boss; an ambush doesn't count.
- In Ink-Stained Steel Sakura a Siren transport may come out once the flagship goes down (Grand Capture), with a modified game: the official one freezes on it.
- Meowfficer map skills take effect.

### Operation Siren

- A Siren sector handed over can give T4 Random Gear Parts and Coordinate Loggers, fewer than fighting there (half a Promoted Pawn's chances); it gave none.
- The daily missions come from a weekly deck: each of the 37 once a week, five a day and six at the weekend. A story, research facility or collection mission already turned in is never given again; the dailies and the Arbiter's are.
- The Operation Siren story advances chapter by chapter, tutorial included.
- An operation starts with 2,000 Operation Supply Coins, and only the Arbiters and the Abyssal Sirens give loot for the parts of their health they lose (the tutorial's Siren fleet gave an Abyssal Siren's).
- The story's missions pay 100 to 1,500 Operation Supply Coins each and the Research Facilities 100; what a commander was owed for the ones already done comes once, by mail. A resource node gives 20 coins at corrosion 1 and 45 at corrosion 2, and a story or map crate with no table of its own an Emergency Repair Pack and 1.4 times a node's coins, as the official game's tutorial does.
- The Operation Siren story goes on past each chapter: its end takes the fleets to the next sector (Liverpool after Chapter 1, and the same after 2 and 3), Dakar has the events of Chapter 4-3, and the fleets come in on a story map where its story begins, by the official game's own cells on the maps where they are known. It can be played from the prologue to the Arbiters. Worlds that had stopped on the way go on.
- The fleets come in on an Abyssal Zone before its gate and on a Siren Stronghold beside its two allied nodes, two and two, not on the edge of the map, where its walls closed them in. Each Blockade Device of a Stronghold goes off when the Siren control falls under what it says (80 %, 60 % or 50 %): one of the layouts could not be finished.
- All twelve "Investigate Siren Research Facility" missions can be finished, and their zones secured after them: switches, currents, towers, corrosion, pillars, ice that comes back, portals and tiles, with the other fleets waiting out of the way; in the first ones the defense fleet takes the place of the device that led out. A mission's device doesn't stay under an island, and comes back while the mission isn't done.
- A whirlwind throws a fleet over what is on the way, and no weather leaves one over something to reach: a Promoted "Pawn" under it could not be fought, and Auto Search went back to it without end.
- A Weather Anomaly Node is reconnoitred by moving a fleet onto it, and goes away: with two in a zone, Auto Search never ended.
- The Sirens the game shows in their own window keep the health the last battle left them, and the ones of the Abyssal Zones show their weakness after the first.
- Securing a sector gives 10 Specialized Cores, and META Coordinates bring the Dossier's along, up to 200 a day: the META ships of past seasons can be fought. Data Logging Towers, Regroup and Rest and the repair ship give what they say.
- Story stages open in order and survive the monthly reset.
- Operation Siren zones no longer wall in enemies or rewards behind islands, nor behind the currents that a Weather Anomaly Node brings, and nothing that has to be reached is left on top of an island: the devices that lead to a facility, the resource nodes and the hidden rewards go to the nearest open sea.
- Weather and fog zones can be secured.
- Archive zones and abyssal zones are playable.
- Obscured Zones have their Rally Points, devices and reinforcements.
- Traps (fire, EMP, Maelstrom, cold) affect the fleet that steps on them.
- Ports sell their goods, the voucher shop included.
- Fleets heal, submarines follow their order, and loot matches what the game shows.
- Siren Strongholds have their layout, allied nodes and one retake.
- Zone records and achievements are kept.
- A fleet slides over ice when it steps onto it from the next cell too, so the ice puzzles of the Siren Research Facilities work as puzzles.
- META Showdown: an expired boss with a kill still to claim, or with a Dossier auto-deploy running, is kept until it is settled instead of being replaced or given up; an auto-deploy starts only if it ends before the boss expires; a Dossier whose META already reached the last Sync Point target can't be picked again.

### Project Identity

- Navi's rounds, outings, statuses and shop (Oceana) and Lora's cards, readings, talents and 95 events (Explorer) do what they say, with the endings that take a series of events, the shipgirls' blessings and both Assessments' prizes. Where no source gives an amount, the code says it is deduced.
- The Affection of TB, Navi and Lora goes up and keeps what is left over.

### Juustagram

- A post the client keeps in its own tables (663 of them, from December 2019 on) comes with its comment options and the answer to each, from those same tables: before, the server didn't know them and the feed held the latest two dozen.
- The answers to a comment on a newer post appear after a few seconds, as in the game; their texts are translated from another region's server, since no English capture holds them, and so are the four newest posts (Imperatritsa Mariya, Sinop, Molotov and Mecklenburg's Port Tale).
- The red envelopes of the Dragon Empery group chat give their coins, once each.
- As in the official server, a new commander's feed starts empty: a post is pushed to whoever plays while it is new.

### Events

- From Zero to Hero's "Blessings Unlocked" counts the Manjuu temple's blessings, as the game's own rule opens them (10, 30, 70 and 120 prayers at a statue, its fifth with the other four).
- World-Spanning Arclight's Ally Support gauges work: the squad gauge fills with 4 defeated enemies and the Kaiju one with 10 moves (both full from the start in Clearing Mode), their support goes on for the rest of the sortie, and "Achieve 60 victories with the Ally Support Gauge maxed" counts.
- DATE A LANE: the clear that seizes a sector mails its full Sector suppression reward (an augment module and Wisdom Cubes), as the game's help says.
- Letters from Valley Hospital: a won investigation drops, besides its PT, a campaign boss battle's coins, one or two gear parts of its tier and, at times, its design (no source gives these; they were not given).
- A War Archives entry outside its time window can't be played, as the game shows it locked.
- Cruise passes work: PT, weekly missions and rewards.
- Event pages work: PT rewards, collections, coupons, magazines, sign-ins.
- Level rewards and the research catch-up can be claimed.
- Event maps pay PT, with the first-wins-of-the-day bonus.
- A coalition replayed from the War Archives (Frostfall, Welcome to Little Academy) costs its Data Keys on the server too (1, 2 or 3 by series): the game took them on its side only, and a series could start without them.
- PT pages, rankings and avatar frames follow the PT earned.
- Limited construction banners work, with their rate-ups, pity exchange and tickets.
- Boss rush events are playable, auto-battle included.
- The War Archives keep the progress of a boss rush archive when another one is started: switching between them waited for an answer the server never gave.
- Picture puzzles and their map clues work.
- The easter egg of the Depot in Veritas Academy gives the toy it finds; without a prize the screen stayed loading for good.
- Event boss battles and boss stages are playable, with their rewards: the Custom Challenge keeps its best score, worked out as the official one, and gives its 33 prizes; an EX stage keeps its record and its ranking.
- The companion ships' Trust (Shinano-chan, Little Spee, Taihou-chan and the others) comes from the bosses of the campaign from chapter 3 on and of the event, double with her afloat.
- Monopoly boards, Puzzle Connect, Reverse Pac-Man, Zuma and other event mini-games are playable and give their rewards. The seven rounds of a minigame give 15 UR vouchers each when the event's UR exchange page lists it as one of their sources.
- Event hubs are playable: buildings, hot springs, the inn, the Mall, the villa, the frontier town, the island camp, the castle, Dreamland, the shrine and the liner.
- More event pages work: the Wishing Well, votes, event commissions, lent ships, skin stories, red envelopes, lotteries, the Ninjutsu Dojo and Valentine letters.

### Performance

- The settings table is read once instead of on every request that asks for it: a move on a campaign map takes about a twentieth of the time.
- Every table is read once, with its overlay and its rules, and the rules only rewrite the rows they change: the load at start takes a third of the time and the first login after a start, half.
- A login no longer writes the archive entry of every ship owned, only the ones a ship raises: with a large dock it takes a fifth less.
- Each database query runs through a statement prepared once for its text instead of being compiled at every run: a query takes less than half the time.
- Working out the tasks after a request reads the open frontier town, the claimed tasks and the activities' lists once instead of once per task: a request that grants a reward takes less than a third of the time while such an event runs.
- A request with task events reads the commander's ships once for the passes that work progress out from them, not once per pass.
- The transactions of the server write one at a time, each starting the moment the one before ends: a request that arrives while something else is writing no longer waits in steps of the system clock (16 ms and more on Windows).

### Extension points

- Other code can change the server's rules through extension points without editing the engine; `go build -tags core` builds the engine alone.

## Single-player layer

What each single-player release changed, with the engine it is built on and its client pack, is in [`changelog/single-player/`](changelog/single-player/README.md).

### Timeline

- **2026-12-26** ([`v2026.12.11`](changelog/single-player/v2026.12.11.md), with the client pack of the same tag) — The engine of `core-v2026.12.11`. Twenty rotations, `r01` to `r20`, with every event since the English server opened in August 2018: the ones of the past had a few and are whole now, among them the collaborations with Neptunia, Kizuna AI, hololive and THE iDOLM@STER, and Swirling Cherry Blossoms, Mirror Involution, Tower of Transcendence and Abyssal Refrain. Each rotation has every page, banner, pack, outfit and campaign of its dates. The guild's bots fight the operations with you. The client pack repairs some forty errors of the official game, the battles that never ended among them. The game goes to the EN client 9.4.88, and r20 has what came out on December 24.
- **2026-12-20** ([`v2026.12.10`](changelog/single-player/v2026.12.10.md), with the client pack of the same tag) — The engine of `core-v2026.12.10`. The static bots have 1,229 fleets, a set of their own each: the stronger ones are what players play, from the exercises of each year to the fleets recommended by role and faction, measured in the game's own combat. The exercise page follows the standings while you play. A mini-event of the gallery stays on the panel until you confirm it is over, and a run of repeated sorties no longer stops at 10.
- **2026-12-20** ([`v2026.12.9`](changelog/single-player/v2026.12.9.md), with the client pack of the same tag) — The engine of `core-v2026.12.9`. Static bots: 450 made-up commanders who play an exercise season of their own, fill the guild with members who lend ships for its boss, own the META Showdown bosses of others and have twelve guilds on the join page; all of it off until a profile turns it on. Every button of an event's page in a rotation leads to that event, and `r05` gets back its challenge missions. In the client pack, the Guild tab of the shop says why it is closed, the boss of a guild operation shows up as soon as it can be fought, and the dock, the login and the way back from a menu take less.
- **2026-12-19** ([`v2026.12.8`](changelog/single-player/v2026.12.8.md), with the client pack of the same tag) — The engine of `core-v2026.12.8`, on the EN client 9.4.85 (the same game, 9.4.3): the server, its data and the client pack go together. A new last rotation, `r14` (December 2026): To You, My Hero with the prelude of Black Sun, Le Fantasque's Romantic Journey and the Admiral Nakhimov blueprint catch-up (the three leave `r13`, whose events stay as they were), and the cruise pass of December and January. A real-money pack that gives a CG illustration stores it at once. Juustagram follows the new client: the posts it now keeps use its own texts, and its six new posts wait until a source has them. In the client pack, the coloring books of past events open their own screen, `r08`'s Commission Exchange shows its Plan IV, every card of the Events bar has its event's art, and an event's locked maps say which stage to clear.
- **2026-12-15** ([`v2026.12.7`](changelog/single-player/v2026.12.7.md), with the client pack of the same tag) — The engine of `core-v2026.12.7`. `$ day` renews everything again, the island's last season stays open, the maps' event PT formula also pays the events whose points are an item (the Tempesta events), and the client pack fixes the screens of past events that fail on 9.4.82 in all 17 rotations.
- **2026-12-13** ([`v2026.12.6`](changelog/single-player/v2026.12.6.md), with the client pack of the same tag) — The engine of `core-v2026.12.5`, unchanged. The client pack repairs 21 bundles the EN client 9.4.82 ships with their materials or pictures emptied (Private Quarters furniture that showed in pink, the Bulin pages of April Fools' Day, the page of Essex's frame, the relic lists of the card game) and fixes Private Quarters: the camera keeps its filters' icons, a shipgirl answers as soon as you enter the Beach, the Café or the Garage, and three of its mini-games move smoothly. The basic download no longer lists bundles that belong to another of the game's lists, and the local CDN keeps the pictures it serves inside their folder whatever name is asked for.
- **2026-12-13** ([`v2026.12.5`](changelog/single-player/v2026.12.5.md), with the client pack of the same tag) — The engine of `core-v2026.12.5`. Juustagram's feed follows the rotation: every post up to the end of its period, with the 17 New Year posts of 2020 the EN client never translated; its pictures are kept by the local CDN.
- **2026-12-12** ([`v2026.12.4`](changelog/single-player/v2026.12.4.md), with the client pack of the same tag) — The engine of `core-v2026.12.4`. With several events open, the leaderboard of an event opens its own ranking (it froze the game), and a mission whose claim was refused can be claimed again at once. The client pack carries the game's icons, so a new installation's admin panel has its pictures with nothing to unpack. For testing, Clearing Mode and its auto search on stages not cleared yet (`clearing_mode_anytime` in `client_options.json`).
- **2026-12-12** ([`v2026.12.3`](changelog/single-player/v2026.12.3.md), with the client pack of the same tag) — The engine of `core-v2026.12.3`, on the EN client 9.4.82: the game has to be 9.4.3 and the client pack the one of this tag. The last rotation (`r13`) reaches December 2026: Emergency Module Development, Call to Arms: Black Sun with Prelude of the Entombed, and the Admiral Nakhimov blueprint catch-up. With several events open, each shop tab has its event's name, a map stays with the event that lists its chapters, an older rate-up notice shows its pool's background, and a group of packs sells as the one pack the client shows. The admin panel's pictures come from the local CDN first (its mirror, or the files of a whole client in `client_files`): since 9.4 the official CDN doesn't have the bundles that come inside the game's OBB, which are most icons, so `client_files` also takes the OBB unpacked.
- **2026-12-11** ([`v2026.12.2`](changelog/single-player/v2026.12.2.md), with the client pack of the same tag) — The engine of `core-v2026.12.2`. Profiles: the server folder is the `vanilla` profile (the official balance with the rotations and a shop with nothing to pay, the development aids off), `custom` adds only multipliers, all at 1, and a database is played with one profile. A new installation gets the official clock: the server folder of `v2026.12.0` and `v2026.12.1` carried one installation's own. The game shows the values the server gives (raids, battle speeds, sorties) and, with the client pack of this tag, won't start without the server's tables file. The refilled ship morale shows at once; War Archives entries newer than a rotation stay closed.
- **2026-12-10** ([`v2026.12.1`](changelog/single-player/v2026.12.1.md), with the client pack of the same tag) — The engine of `core-v2026.12.1` (salted passwords for the client's own login, numbers checked before they are narrowed); the layer checks the numbers it reads the same way.
- **2026-12-09** ([`v2026.12.0`](changelog/single-player/v2026.12.0.md), with the client pack of the same tag) — Rotation fixes: events moved to the rotation of their own period, pages that showed the wrong run. A client installed from nothing gets the client pack in its first download; `INSTALL-CLIENT.md` takes a new PC from nothing to the game, with the client pack in its own repository.
- **2026-12-08** — Each rotation sells the packs and runs the cruise pass of its own period; the cruise passes of 2021 to 2023 work; one rate-up notice per permanent pool. The local CDN serves the table changes as a file, the art of the active rotation, a mirror of the official CDN and a client's own files.
- **2026-12-05** — Log files.
- **2026-12-04** — Chronological rotations: thirteen from July 2022 and four historical ones, each keeping its own progress, with the event runs the client removed rebuilt from the public data history. `$ day`, events open from their first day, the dorm proof of concept.
- **2026-12-01** — The events of a rotation open together; pages that earn trust on bosses.
- **2026-11-30** — The server's day at any hour, the local CDN for patched bundles, `client-tables`, the shop by rotation.
- **2026-11-29** — The first single-player switches: resources, packs, construction rates, timers, shops, shipyard, bots for exercises and the guild, EXP and drop rates, daily raids, META Showdown, Handbook and Research Academy; the first event rotation.

What follows says what each feature does when it is on. A new installation plays the `vanilla` profile, which has the rotations, the shop by rotation, the bots and the battle speeds, and leaves the rest off (Foundations).

### Foundations

- Every layer feature is switched on or off from its JSON file; a mistake in one leaves only that feature off.
- Configuration profiles: `profile.json` in the server folder names one, and the files in `profiles/<name>/` replace the folder's files of the same name; its `table_overrides.json` adds its rules to the folder's, and a rule with the `name` of one of the folder's takes its place (or drops it, when disabled); a folder rule can also be named by starting its comment with `[<name>] `, which any version of the server reads. Without `profile.json` everything is read as before.
- The server folder is the `vanilla` profile, the one an installation plays without `profile.json`: the official balance with the event rotations, the shop by rotation with nothing to pay, the bots (rivals, guild and META bosses), battle speeds up to x4, map stories skipped and the Monopoly board's rules. An event opens day by day from the moment its rotation is chosen. The features it leaves off keep their notes and keys in their files, switched off. The layer's tests run with a generous profile of their own, kept as test data; an installation may keep profiles of its own too. `belfast profile use <name>` (or `vanilla`) switches a database to one, backing it up first; `profile.json` is each installation's own and git ignores it.
- A `custom` profile comes with the server: the vanilla profile plus only the multipliers of what is gained, spent and waited (commander EXP, skill books, enhancing, affinity, a boss's items, event points, Operation Siren's loot, Daily Raid loot, the Research Academy's costs and rewards, META Sync Points and books, waits, the research ship tasks' targets, the guild shop's limits, the dorm's food expansions and meals, the score of an Exercises win, the battle speeds), all at 1: it plays as vanilla until a number changes. At those neutral values the features add nothing of their own: a wait factor of 1 is the official wait, a Research Academy blueprint is the official count times the multiplier, the reward packs that only show appear when there is something past the official, and the event points the game lists stay its own while nothing changes them.
- A new installation starts with the official clock: the server folder's `server_clock.json` was one installation's own (the day starting at 01:00 UTC, four days ahead from `$ day` tests, the game's clock at UTC-3) and shipped that way in v2026.12.0 and v2026.12.1. An installation sets its own zone in its profile, and the zone of the game's clock reaches the game only with the server clock on.

### Event rotations

- Past events can be played again in rotations, several at once, each rotation keeping its own progress: twenty, `r01` to `r20`, from August 2018 on.
- With `event_unlock.json` on, the events of the rotation count as begun `days` days earlier, and everything they open day by day (log-ins, mission phases, mini-game stages, pass weeks) is there from the first day, to play and claim by hand.
- A rotation has everything that came out in its dates and nothing else: maps, pages, banners with the ships and rates of their time, packs, outfits on sale and for rent, polls, and the campaigns that ran beside the events (3x Core Data, Rapid Training, Emergency Module Development). An event whose run and rerun would show twice opens once.
- The buttons of an event's page (maps, shop, construction, outfits) lead to that event, also when several run at once; the rounds of a minigame give the UR vouchers the rotation's open shop takes.
- A rotation's War Archives hold what they held in its time: the entries added after its period starts are closed (24 of 55 in the one of May 2024), so an event is never live and in the Archive at once.
- `belfast events list|show|check|use|official` manages the rotations.
- The gem packs of each time are back: the ones the shop sold with the events of 2018 to 2023 (Limited Build Supplies, Limited Strategic Supplies, Decor Tokens Pack, Cognitive Chip Pack, Promise Crate), which today's tables no longer bring, are sold again in the rotation of their period.
- A rotation runs the cruise pass that came out in its own period: the rotations that start in September 2023 and in November 2024 ran the pass that was ending when they start, and run the next one now (October 2023, December 2024).
- A rotation leaves one rate-up notice open for each permanent pool (Light, Heavy, Special): the latest of the period, with the ships of every notice of that pool in it. The build screen shows one notice a pool, so with several open the tab could announce ships the pool wasn't featuring.
- The cruise passes of 2023 work when a rotation opens them: the client lists them with reward rows it never had and with missions that pay the points of their time, so the pass screen (and the main screen's side panel) broke and the pass didn't advance. They get the rewards the client listed for each level back then, missions that pay today's points and a title. Three earlier passes (2021.10, 2022.8 and 2022.12), whose missions the client no longer has, get them back from the data of their time as well: the rotations of those years can have a pass too. The rotation's shop always sells the pack of the pass the rotation runs, so its bonus track can be unlocked.
- The last rotation, `r20`, starts on 2026-12-10 and the earlier rotations keep their cuts: a new event with maps no longer moves events between rotations. A rotation that starts while the commander has an event of the previous one under way (the prelude of Black Sun, in the one before it until v2026.12.8) carries its progress over when the server starts once with the new rotation list before the switch.
- Juustagram holds every post up to the end of the rotation's period: the ones from before it already read, the period's own new. A later post or dated group chat waits for its rotation (`juus.json`). The New Year posts of 2020, which the EN client has as "Future Content", are translated, and the texts it shows with stray bars or in the wrong place are put right (`juus_texts.json`).
- The Black Friday page of 2023 is the one of its English run: the client's table keeps that activity with the page a later run on another server gave it, in Chinese.
- The fireworks stall of the Lunar New Year plaza of 2023 opens that year's fireworks page: the client's constant names the page of 2024.
- Rotation fixes: the outfit shop opens in the rotation of 2022-07 (the coupon event of that September worked with a kind of coupon the client no longer has, and is out of the rotation); Springtide Inn Online no longer carries the story and missions of the 2024 western town; Little Taihou joins with her mission; the Yorktown II rerun has its B1/D1 mission back.

### Server

- The server's day can start at any hour, and `$ day` in the world chat starts the next day: everything counted by day, week or month starts over as it would at midnight (the login prizes, the raids, the donations), and what was under way is a day further on.
- The log is kept in daily files.
- Switching rotations no longer deletes part of a table's saved rows as if they were all of them when the database read stops early; the file log and the first server tables file at start-up no longer stop the server on a failure.
- The game logs in only with the server's tables file in hand: with the local CDN on, while the file is not set up or could not be made, a login is refused and the game shows the server as not ready (the log says why). A modified game that did not load the file shows a notice and closes instead of entering with its own tables. With the local CDN off, the start-up log warns that the game gets none of the server's table changes.
- A database remembers the profile it is played with, and the server won't start it with another one: `belfast profile list|show|use <name>` shows and switches the profile, with the server stopped, backing the database up first. The server clock, `$ day`, the rotation and the unlocked and deleted events follow the profile too, and `$ day` replaces the clock file instead of writing over it.
- What the game shows of the Daily Raids comes from the server: their attempts and the days they are open reach it with the server's tables, so it shows the real count, and `client_limit` is no longer needed. `client_options.json` sets the battle speeds of the speed button and the cap of multiple sorties for each profile: without them the game does the official.

### Economy

- With the ship morale refill on, the game sees the ships at that morale from the first login, and the refill during a session tells the game which ships it raised; before, the morale shown stayed lower until the next login.
- Gold and oil can stay at a fixed amount, refilled every minute.
- Real-money packs are free: the purchase is still refused and the server delivers the content, by mail or, with the shop by rotation, at once.
- `pay_packs: false` in `shop_scheme.json` sells no real-money pack at all, the cruise pass's included: the game sees them as ended and the server never delivers one.
- `gems_free: true` in `shop_scheme.json` gives the Gems tab's gems for free, and the game shows them free. The `vanilla` profile sets it: its shop is the game's own, with every real-money pack, the Trade License and the gems free, each pack in its own menu, and the packs of the rotation on sale.
- The shop sells the packs of the active rotation; the general and guild shops sell more.
- A rotation's shop sells the packs that came out in its own stretch of the game's history: from the release of its first event to the eve of the next rotation's first one. A rotation whose events run on the rows of a later rerun no longer sells the packs of the years in between.

### Rates and timers

- Waits (construction, commissions, research, classes) can take seconds.
- Construction rates, EXP, item drops and affinity can be raised.
- The five μ ships of Heart-Linking Harmony leave the median build time: the engine has their real time now.
- `drop_rates.json`'s draws for common enemy fleets come from every tech pack and gear part pool of the stage, as the boss's.

### Campaign maps

- Missile damage and enemy airstrikes have values of their own (`map_strikes.json`), and enemy ship drops too (`map_ships.json`).
- `ship_exp_multiplier` in `exp_rates.json` sets the ships' EXP, 1 by default.
- Three stars on every won map and no daily quotas. The stories of the maps play, as in the official game; `skip_chapter_stories.json` skips them.
- Clearing Mode, its auto search and repeated sorties on a stage below 100 %, in every stage that has the mode (1,018 of 1,161: EX stages, escorts and some SP don't), whose progress goes up as usual. For testing.

### Events

- Old events pay PT on their maps and their side pages give rewards where the game's data has no figure; the maps' formula pays an event's points also when they are an item, as the Tempesta events' coins.
- With several events open, the leaderboard button of an event opens that event's ranking; it asked for a tab that only exists with one ranking open, and the game froze.
- A refused claim of event missions no longer leaves them marked as being sent: one claimed afterwards was paid and stayed on the screen as unclaimed, and made the next "Collect All" fail.
- Event pages that are nothing but rewards leave the Events panel once everything in them is claimed (`finished_pages.json`), as an official page does when its time is up. A mini-event replayed from the gallery stays until you confirm on its page that it is over, the step that frees the gallery for another one.
- The island's last season of the client (V, Winter Wanderlust) stays open past 2027-02-01, with its shops, goods and tasks: the client has no later one, and the island would have been left without a season.

### Bots and guild

- A census of 450 made-up commanders (`bot_census.json`), each with a name, a level and two to four of 1,229 fleets measured in the game's own combat, plays the part of other players. No two bots have the same fleet, and the stronger ones play what players do: the fleets that led the exercises of each year, and the ones recommended by role and by faction. They are fixed, and each system that uses them has its own file and switch.
- Exercises (`exercise_bots.json`): the census plays a season among itself, worked out from the clock and never stored. Bots win and lose, change fleets at every refill and end as high as their fleets allow. A commander's win counts for up to two attempts that ran out unused (`unused_attempts`). The page of a commander who is playing follows the standings as they move. Rivals can also be written in the file, with a fixed score.
- The guild (`guild_bots.json`): virtual members that donate, chat, do missions and join operations, named by the census. They send a fleet to an operation's mission together with the commander's, fight its boss battle by battle, leaving the last one, and lend two ships each for it. They follow the commander to a new guild, right after it is made.
- Guilds of bots (`bot_guilds.json`): twelve on the join page and in its search. They take applications and answer none, and refuse one within a day of leaving another guild.

### Operation Siren and META

- Operation Siren can give more loot.
- META Showdown is playable alone: bot support and bosses owned by bots (and, as options, free summons, no oil and more Sync Points), `guild_count` of them by members of the commander's guild (under the guild's tab). Support comes from whoever is asked: the guild's bots or the world's.

### Comforts

- Daily raids can be open every day, with more attempts.
- Research can cost less and give more, and shipyard tasks need less grinding.
- The shipyard tasks a factor lowers (`blueprint_tasks.json`) show their lowered target in the game, which counts, shows and claims against the same number as the server; the tasks that ask for items or coins ask for the lowered amount too.
- The guild operation's daily fights and monthly joins that `guild_boss.json` changes reach the game with the server's tables, and it gets the real counts: an unlimited month is 99 joins on both sides. `client_limit` is read and ignored.
- A campaign boss lists before the battle the Puzzle Connect fragments it pays while the page runs.
- The file of the server's table changes is made again on each new server day (and after `$ day`): what the server derives for the game from what is open, such as a banner's rates or the event points a stage shows, is that day's.
- A banner the server features its own limited UR on gets its rates text in the game even with the game's own construction rates, so the help window names the ship the server draws.
- The dorm holds more ships and trains on both floors.

### Client

- `belfast client-tables` lists what a patched client must read to match the server; a local CDN can serve patched bundles.
- The local CDN can also serve those table changes as a file the game downloads when it starts (`server_tables` in `local_cdn.json`): a change of rotation or of a rule then reaches the game with nothing rebuilt on the client side.
- The local CDN can keep what the official CDN served (`mirror`) and serve the bundles of a client's files directory, or of the game's OBB unpacked (`client_files`): the game then needs the official CDN only for what was never downloaded here.
- The art that changes with the rotation (the main screen's carousel and event entry, the page of an event the client keeps only the last run of) can be made once for every rotation: the local CDN serves the folder of the rotation the server runs (`rotations` in `local_cdn.json`), with the table rows that go with it. Changing rotation is then `belfast events use <id>` and a restart.
- `local_cdn.json` is the installation's own file and is no longer shipped: it holds what was built for its client. `local_cdn.example.json` lists its settings; without the file the local CDN stays off.
- The local CDN no longer looks at every bundle it serves on each request, nor reads them all when the server starts: a request takes a fraction of a millisecond whatever the number of bundles, and their md5s are kept between starts (`.local_cdn.sums`, beside `local_cdn.json`) for the size and the modification time each file had. A bundle rewritten while the server runs is served with its new md5 within two seconds.
- A client installed from nothing that downloads only its basic assets gets the pack's bundles and the server's table changes in that download: the local CDN adds their names to the group file of the basic download (`splitpack/group_default_res`) and lists it with its new size and md5. Before, they came at the end of the game's background download, and the game started without the server's table changes. A bundle of another of the game's lists (Private Quarters, the maps) stays in its own and comes with it.
- `INSTALL-CLIENT.md` installs the server and the game client on a PC with nothing: what is needed, the client pack and its `local_cdn.json`, the emulator, the game without opening it, the gateway, the first download and moving a commander to a new installation.
- The server finds the client pack cloned as `client-pack/` beside the data folder (`client-pack/local_cdn.json`) when the installation has no `data/EN/server/local_cdn.json` of its own; `events check` reads the same file.
- The client pack carries the game's icons as it ships them (25,558 bundles, 392 MB), served through `client_files`: most come only inside the game's OBB, so the admin panel of an installation without it had no pictures, and one a later version of the game drops stays available.
- The client pack repairs what the EN client ships broken since 9.4.82: 19 bundles whose materials, animations or pictures came out empty, and the errors of Private Quarters' own scripts (the camera's filter icons, the gift window, the phone's missing backgrounds, the mini-games' timing, a shipgirl that didn't answer on entering three of the rooms).
- The client pack repairs the screens of past events whose scripts fail since 9.4.82: the pirates' shipyard of Tempesta and the Fountain of Youth and the ghost stories of Tempesta and the Sleeping Sea froze the game, the card battles of 2023-08 never started (the client dropped the shells, barrages and torpedoes some cards fire), the story page of An Encounter Beneath Clear Skies didn't open, nor did leaving the Spring Festival banquet after cooking. The coloring books of past events open their own screen: the client sends every one of them to the one of 2026.
- The client pack repairs the errors of the official game's scripts that froze the game or a battle (a boss sunk by its own damage, a ship going back into the smoke, an order that ends during Auto Search, screens left while loading, four chats of Private Quarters) or showed something wrong until it was opened again.
- With the client pack, the minigames answer an emulator's W, A, S and D as keys, and each event button of the main screen has the picture and the destination of its event.
- With the client pack, a run of repeated sorties goes up to the server's count (`multiple_sorties` in `client_options.json`), past the 10 the game kept to.
- The client pack makes the game's own menus lighter: a list of icons keeps its speed in a long session, gear transformation opens without a freeze, the rewards of several sorties show at once, logging in and leaving a scene freeze the game for less time.
- With the client pack, the Guild tab of the shop has the lock of the other closed shops while there is no guild and says so, and opens as soon as there is one; the boss of a guild operation shows up when its last mission ends, without leaving the page; a ship in a Tactical Class comes back if her card doesn't load.
- With the client pack, the game's own login panel (username and password, turned on by `server_config.txt` in the game's data folder) and its button on the title screen are in English.
