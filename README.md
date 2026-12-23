# Belfast Chronicle

A private server reimplementation of [Azur Lane](https://en.wikipedia.org/wiki/Azur_Lane), written in Go, set up for **one player**: past events playable again in chronological rotations, and a set of switches that make a private server comfortable to develop and test on.

This branch is the engine of the `core` branch (the official behavior for the EN client 9.4.85, see that branch's README for its full feature list) plus an **optional single-player layer**. Every layer feature is a file in `data/EN/server` with an `"enabled"` switch; `go build -tags core` leaves the whole layer out.

- [Status of this branch](#status-of-this-branch)
- [Profiles](#profiles)
- [Event rotations](#event-rotations)
- [Development and testing aids](#development-and-testing-aids)
- [Proof-of-concept systems](#proof-of-concept-systems)
- [Infrastructure](#infrastructure)
- [Testing status](#testing-status)
- [What is not included](#what-is-not-included)
- [Getting started](#getting-started)
- [Branches and releases](#branches-and-releases)
- [Acknowledgements](#acknowledgements)

## Status of this branch

This is a **development build**. The rotations are the main feature and are meant to stay. The server folder, `data/EN/server`, is the **vanilla** profile: the official balance with the event rotations and a shop with nothing to pay. Most of the other switches exist to make developing and testing fast (resources that never run out, timers of a few seconds, generous rates): they are **off** in the server folder, are **not** a design for how the game should play, and come on only in a profile of your own (see [Profiles](#profiles)). The progression stage (how fast a player levels, earns and spends) is still to be done, and so is the final shape of the shop.

Some layer features change values the game also reads from its own copy of the tables (event dates, prices, limits, event screens): they only show as intended with a client that reads the server's values. That client is the official one plus the **client pack**, kept in its own repository, [belfast-client-pack](https://github.com/Narux722/belfast-client-pack): the bundles the server's local CDN gives the game the first time it opens (patched scripts, recovered event screens, and repairs of what the official 9.4.85 ships broken), and the game's icons for the admin panel. This repository itself distributes no client files or game assets.

## Profiles

A profile is a set of configuration files. The server folder `data/EN/server` is the **vanilla** one: what an installation plays without choosing any. `profile.json` in that folder (`{"profile": "<name>"}`) chooses `data/EN/server/profiles/<name>/`, whose files replace the folder's files of the same name; its `table_overrides.json` adds its rules to the folder's.

| Profile | Where | What it is |
|---|---|---|
| `vanilla` | the server folder | The official balance with the event rotations: the rotations and the event runs the client removed, every event open from its first day, finished reward pages taken off the panel, the shop of each rotation's period with real-money packs, the Trade License and the gems free (the purchase itself is still refused), map cutscenes skipped, log files. Everything in [Development and testing aids](#development-and-testing-aids) is off, and so are the [proof-of-concept systems](#proof-of-concept-systems) but the shop by rotation and the Monopoly boards. |
| `custom` | `profiles/custom` | The vanilla profile plus only the multipliers of what is gained, spent and waited (commander EXP, skill books, enhancing, affinity, a boss's items, event points, Operation Siren loot, Daily Raid loot, Research Academy, META, waits, research ship tasks, guild shop limits, dorm food), all at 1: change a number to tune it. |
| your own | `profiles/<name>` | Any switch's file copied in, with `"enabled": true` and the values you want. |

A database remembers the profile it is played with, and the server won't start it with another one: `belfast profile list|show|use <name>` lists, shows and switches the profile, with the server stopped, backing the database up first. The start-up log names the profile in use.

## Event rotations

Past events come back in **rotations**: each rotation opens the events of one stretch of the game's history, all at once, with their maps, pages, shops, cruise pass, construction banners and gem packs of that time. Each rotation keeps its own progress: leaving one stores what was played and coming back to it restores it.

- `belfast events list|show|check|use|official` lists, describes, checks and activates them (`use` takes the identifier in the tables below; `official` goes back to the client's own calendar). Changing rotation is `events use` and a restart.
- Event runs the current client no longer carries were rebuilt from the public history of the game's EN data: 447 activities, 968 missions, 183 map stages and 10 polls.
- Each limited banner draws from its own pool; rate-ups, pity exchange and tickets work.
- The shop of a rotation sells the packs released in its period; each rotation runs the cruise pass of its period.
- All the days of an event (logins, daily phases, weekly pass missions) are available from the first day, to be claimed by hand.
- The campaigns that ran beside the events are in the rotation of each of their dates: Rapid Training, Emergency Module Development, the 3x Core Data weeks, the Commission Exchange Plans. Each rotation also sells and rents the outfits of its own time.
- **Juustagram** follows the rotation: its feed holds every post up to the end of the period, with the comments to pick and the girls' answers, and the group chats and Port Updates of that time.

The rotations follow the EN release order from July 2022 on, one after the other, without mixing two runs of the same event. The game keeps only the **latest run** of each event's screens, so a page may show the dates or the "Rerun" label of a later run (see [What is not included](#what-is-not-included)).

### July 2022 – November 2022 (`r01`)

- **Main events**: Aquilifer's Ballade (Jul 28), Operation Convergence (Aug 18), Manjuu Campus with Violet Tempest, Blooming Lycoris (Sep 15).
- **Other events**: Call to Arms: Sardegna Empire with Splendorous Invitation; Charge! My Trusty Steeds!; Manjuu Fast Food; Call to Arms: Sakura Empire with Tranquil Sea, Distant Thunder; Manjuu Ice Cream; A Magnificent Banquet; Akashi's Gratitude; Rising of the Ship Heroes!; The Pursuit of Little Spee; Fight On, Royal Maids! (Part 3) with Halloween Hijinks; Black Friday 2022.
- Research catch-ups (Mainz, Cheshire), two rate-up banners and the cruise pass of August 2022.

<details><summary>Screens of this rotation</summary>

![July 2022 – November 2022: the rotation's event pages and screens](https://raw.githubusercontent.com/Narux722/belfast-client-pack/main/images/rotations/2022-07_2022-11.jpg)

</details>

### November 2022 – May 2023 (`r02`)

- **Main events**: The Alchemist and the Archipelago of Secrets (Nov 24), Parallel Superimposition (Dec 22), Revelations of Dust (Feb 23).
- **Other events**: Call to Arms: Sea of Stars with Causality Transposition; Vacation Resort; Spring Festival Banquet Prep; Happy Lunar New Year 2023 with Winter Pathfinder; Spring Breeze Leisure; Sweet Workshop; Call to Arms: Royal Navy with The Queen's Ordinary Day; Frostfall; One-Punch! Bulin!; Big Lessons for the Little Lady; Call to Arms: Iron Blood with The Weaver's Omen.
- Research catch-ups (Champagne, Friedrich der Große, Marco Polo, Ägir), three rate-up banners and the cruise pass of December 2022.

<details><summary>Screens of this rotation</summary>

![November 2022 – May 2023: the rotation's event pages and screens](https://raw.githubusercontent.com/Narux722/belfast-client-pack/main/images/rotations/2022-11_2023-05.jpg)

</details>

### May 2023 – September 2023 (`r03`)

- **Main events**: Confluence of Nothingness (May 25), Anthem of Remembrance (Aug 3), The Fool's Scales (Aug 17).
- **Other events**: Pristine Leaves, Rich Warmth with Uncharted Summer; Golden Conductor; Passionate Confession Practice; Soaring Apsaras; Reflections of the Oasis; May Life Soar Anew; Víla of the Crystal Lake; skin, frame and catch-up pages of the period; a rate-up banner; the cruise pass of the period.

<details><summary>Screens of this rotation</summary>

![May 2023 – September 2023: the rotation's event pages and screens](https://raw.githubusercontent.com/Narux722/belfast-client-pack/main/images/rotations/2023-05_2023-09.jpg)

</details>

### September 2023 – December 2023 (`r04`)

- **Main events**: Effulgence Before Eclipse (Sep 14), Tempesta and the Fountain of Youth (Oct 26), The Ninja Scrolls: Azur Flash (Nov 23).
- **Other events**: A Different Dance; High-Speed Raceway; Tempesta's Secret Shipyard; A Bump in the Rainy Night; Black Friday 2023 with its gift packs; the Popularity Poll of 2023; skin and frame pages; a rate-up banner; the cruise pass of October 2023.

<details><summary>Screens of this rotation</summary>

![September 2023 – December 2023: the rotation's event pages and screens](https://raw.githubusercontent.com/Narux722/belfast-client-pack/main/images/rotations/2023-09_2023-12.jpg)

</details>

### December 2023 – May 2024 (`r05`)

- **Main events**: Light-Chasing Sea of Stars (Dec 21), Snowrealm Peregrination (Feb 29), Heart-Linking Harmony (Apr 25).
- **Other events**: New Year 2024; Spring Festive Fiasco; Valentine's Day 2024; The Bard's Poem; the Monopoly board; From Zero to Hero; Spider Lily's Redolence; Sharing Sweet Slumbers; skin magazines, research catch-ups (Chkalov, Brest) and the liner sign-in; the cruise pass of the period.

<details><summary>Screens of this rotation</summary>

![December 2023 – May 2024: the rotation's event pages and screens](https://raw.githubusercontent.com/Narux722/belfast-client-pack/main/images/rotations/2023-12_2024-05.jpg)

</details>

### May 2024 – August 2024 (`r06`)

- **Main events**: Light of the Martyrium (May 21), Interlude of Illusions (Jul 25), Windborne Steel Wings (Aug 15).
- **Other events**: Today's Conducting Practice; Welcome to Little Academy; Baker of Heart into Sweets; Voltage Rising; skin pages, the Rupprecht research catch-up and the outpost tasks; the cruise pass of the period.

<details><summary>Screens of this rotation</summary>

![May 2024 – August 2024: the rotation's event pages and screens](https://raw.githubusercontent.com/Narux722/belfast-client-pack/main/images/rotations/2024-05_2024-08.jpg)

</details>

### August 2024 – November 2024 (`r07`)

- **Main events**: Whence Flowers Bear No Fruit (Aug 29), Ode of Everblooming Crimson (Sep 12), Tempesta and the Sleeping Sea (Oct 24).
- **Other events**: Joyous Moments with Sirius; Private Quarters Grand Opening; Black Friday 2024 with its shop, missions and packs; skin pages; the cruise pass of the period.

<details><summary>Screens of this rotation</summary>

![August 2024 – November 2024: the rotation's event pages and screens](https://raw.githubusercontent.com/Narux722/belfast-client-pack/main/images/rotations/2024-08_2024-11.jpg)

</details>

### November 2024 – April 2025 (`r08`)

- **Main events**: Dangerous Inventions Incoming! (Nov 21), Substellar Crepuscule (Dec 19), Paradiso of Shackled Light (Feb 27).
- **Other events**: year-end festivities 2024; Spring Fashion Festa (with its Lantern Festival quiz); Valentine's Day 2025 and its mini-game; Letters from Valley Hospital; The Bulin Brigade in: Down with the Megacorp!; the School Girl outfits' rerun; the survey, skin magazines, research catch-ups (New Plymouth, Flandre) and collection pages; the cruise pass of the period.

<details><summary>Screens of this rotation</summary>

![November 2024 – April 2025: the rotation's event pages and screens](https://raw.githubusercontent.com/Narux722/belfast-client-pack/main/images/rotations/2024-11_2025-04.jpg)

</details>

### April 2025 – August 2025 (`r09`)

- **Main events**: Toward Tulipa's Seas (Apr 24), A Rose on the High Tower (May 20), The Alchemist and the Tower of Horizons (Jul 24).
- **Other events**: the holiday villa; Little Ruler of the Abyssal Kingdom; Illusory Drifters; The Neon City Investigator; The After-School Wait; skin pages and the Kearsarge research catch-up; the cruise pass of the period.

<details><summary>Screens of this rotation</summary>

![April 2025 – August 2025: the rotation's event pages and screens](https://raw.githubusercontent.com/Narux722/belfast-client-pack/main/images/rotations/2025-04_2025-08.jpg)

</details>

### August 2025 – December 2025 (`r10`)

- **Main events**: Secrets of the Abyss (Aug 14), A Dance for Amahara Above (Sep 12), Tempesta and Islas de Libertád (Oct 23).
- **Other events**: An Encounter Beneath Clear Skies; Black Friday 2025; DATE A LANE; Memories in Echo; the Popularity Poll of 2025; the survey, skin and frame pages, the Expo ticket tasks, research catch-ups (Shimanto, Xingdengbao); the cruise pass of the period.

<details><summary>Screens of this rotation</summary>

![August 2025 – December 2025: the rotation's event pages and screens](https://raw.githubusercontent.com/Narux722/belfast-client-pack/main/images/rotations/2025-08_2025-12.jpg)

</details>

### December 2025 – April 2026 (`r11`)

- **Main events**: A Note Through the Firmament (Dec 18), Springtide Inn Online (Feb 26), The Vagabond's Recruitment Plan (Mar 26).
- **Other events**: year-end festivities 2025; A Note Through the Firmament – Final; Light & Shadow Fashion Shoot!; Spring Auction Adventure with Operation Valentine; New Year's Warmth; the Party Dress outfits' rerun; the island's Tactical Simulation; the election's results; collection pages; the cruise pass of the period.

<details><summary>Screens of this rotation</summary>

![December 2025 – April 2026: the rotation's event pages and screens](https://raw.githubusercontent.com/Narux722/belfast-client-pack/main/images/rotations/2025-12_2026-04.jpg)

</details>

### April 2026 – August 2026 (`r12`)

- **Main events**: Vacation Lane – Beachside Brilliance (Apr 17), Alliance Before the Hagiobull (May 20), Miracle by Midnight (Jun 25).
- **Other events**: the 2026 anniversary; The Budding Guardian; The Young Recluse's Treasure Hunt; Guardian Fae of the Mangroves; An Android's Journey; Authentic Horror Story: Escape from White Night Manor!; a research catch-up mini-game; the cruise pass of the period.

<details><summary>Screens of this rotation</summary>

![April 2026 – August 2026: the rotation's event pages and screens](https://raw.githubusercontent.com/Narux722/belfast-client-pack/main/images/rotations/2026-04_2026-08.jpg)

</details>

### August 2026 – December 2026 (`r13`)

- **Main events**: Depths of the Astrarium (Aug 13), Tales of the Paranormal (Sep 8), Tempesta and the Corridor of Fog (Oct 22).
- **Other events**: The Big Shot's Proclamation; The Strict Maid Isn't So Strict; It's Showtime! Angels' Azur Stage; Black Friday 2026; The Transfer Student of Veritas Academy; Emergency Module Development (Dec 3); dorm, frame and research catch-up pages; the cruise pass and research catch-up of the period.

<details><summary>Screens of this rotation</summary>

![August 2026 – December 2026: the rotation's event pages and screens](https://raw.githubusercontent.com/Narux722/belfast-client-pack/main/images/rotations/2026-08_2026-12.jpg)

</details>

### December 2026 (`r14`)

- **Main events**: To You, My Hero (Dec 16), with its race mini-game, skin magazine and Le Fantasque's Romantic Journey.
- **Other events**: Call to Arms: Black Sun, with Prelude of the Entombed (Dec 10); the Admiral Nakhimov blueprint catch-up; the current cruise pass. The rotation stays open: what the game adds next goes here until its period closes.

<details><summary>Screens of this rotation</summary>

![December 2026: the rotation's event pages and screens](https://raw.githubusercontent.com/Narux722/belfast-client-pack/main/images/rotations/2026-12_2026-12.jpg)

</details>

### Historical rotations

Five more rotations cover the years before July 2022. They are **not** a continuous line like the ones above, and they are kept apart:

| Period | Identifier | Events | What to know |
|---|---|---|---|
| September – December 2018 | `h01` | Visitors Dyed in Red; Visitors from Another Dimension (the collaboration with Neptunia); Operation Divergent Chessboard | The pages of 2018 were deleted from the client: two events have their maps, banners and missions, and no page of their own. |
| April 2019 – September 2020 | `h02` | Ink-Stained Steel Sakura; Akashi's Fanbook; Iris of Light and Dark; Best Wishes to Azur Lane!; Stars of the Shimmering Fjord; Dreams of the Beginning with Dreamwaker's Butterfly | Most of 2020 is missing in between. |
| November 2020 – February 2021 | `h03` | Vacation Lane; Combat Preparation: Iron Blood with Inverted Orthant; Call to Arms: Northern Parliament with Khorovod of Dawn's Rime | Complete, but the events run on the data of their later reruns. |
| April 2021 – November 2021 | `h04` | Call to Arms: Sardegna Empire with Daedalian Hymn and Young Tactician's Learning Log; Mirror Involution with Manjuuland; Soar Fledgling Wings!; Hatsuharu in the Limelight; Upon the Shimmering Blue with Floating Funland; The Flame-Touched Dagger; World-Spanning Arclight | The big events of the period, whole. The last two run on the data of their reruns (2023). |
| December 2021 – June 2022 | `h05` | Tower of Transcendence with Tonic and Tea; Abyssal Refrain; Virtual Tower; Rondo at Rainbow's End with Tales From the Count's Castle; Sugary-Sweet Käsekuchen; Pledge of the Radiant Court with the anniversary's plaza; A Cookie For Mew!; Commission Exchange Plan; Angel of the Iris | The big events of the period, whole, without a cruise pass. |

Their screens: [September – December 2018](https://raw.githubusercontent.com/Narux722/belfast-client-pack/main/images/rotations/2018-09_2018-12.jpg) · [April 2019 – September 2020](https://raw.githubusercontent.com/Narux722/belfast-client-pack/main/images/rotations/2019-04_2020-09.jpg) · [November 2020 – February 2021](https://raw.githubusercontent.com/Narux722/belfast-client-pack/main/images/rotations/2020-11_2021-02.jpg) · [April 2021 – November 2021](https://raw.githubusercontent.com/Narux722/belfast-client-pack/main/images/rotations/2021-04_2021-11.jpg) · [December 2021 – June 2022](https://raw.githubusercontent.com/Narux722/belfast-client-pack/main/images/rotations/2021-12_2022-06.jpg).

Before 2022 the game's data keeps only the reruns of many events, the original runs having been removed from the client, and 80 groups of older event data are not in any rotation yet: these five are playable, and not a whole picture of their years.

## Development and testing aids

These switches exist to make developing and testing fast. They are **not features of the game** and are expected to change or go once the progression stage is designed. Each one is **off in the server folder**: turn it on in a profile of your own, with its file copied there and `"enabled": true`.

| What | File |
|---|---|
| Gold and oil fixed below the caps and refilled every minute; guild coins and ship morale kept up | `infinite_resources.json` |
| Waits of a few seconds (construction, commissions, research, classes, dorm) | `fast_timers.json` |
| Shops refresh every 10 minutes | `shop_refresh.json` |
| Any past pack by typing `$ pack <id>` in the world chat | `extra_packs.json` |
| `$ day` in the world chat starts the next server day at once | `gm_day.json` |
| Construction rates UR 6 % / SSR 26 % / Elite 12 % / Rare 28 % / Common 28 % | `build_rates.json` |
| Commander EXP ×10 without the level-difference penalty, skill books ×3.5, and a multiplier for the ships' EXP | `exp_rates.json` |
| Affinity ×3 (battles, secretary, dorm, gifts) | `affinity.json` |
| More item drops on maps and in handovers; more ship drops from common enemies | `drop_rates.json`, `map_ships.json` |
| Battle speeds up to ×8, up to 99 sorties in a row, Clearing Mode with its auto search on stages not cleared yet, and the Grand Capture of Ink-Stained Steel Sakura, which needs the client pack | `client_options.json` |
| Three stars on every won map, no daily map quotas | `chapter_stars.json`, `map_quotas.json` |
| Enhancement EXP ×20 per material ship | `ship_enhance.json` |
| Shipyard research without its conditions; research tasks always paid | `blueprint_tasks.json` |
| Research Academy at 35 % of the cost, unlimited refreshes, more loot | `research_redesign.json` |
| Daily raids open every day, 10 attempts, more loot | `daily_raids.json` |
| No monthly cap on Specialized Cores | `specialized_cores.json` |
| Guild boss: 10 attempts a day, no monthly cap on operations | `guild_boss.json` |
| META Showdown: free summons, no oil, Sync Points ×6 | `world_boss.json` |
| Operation Siren loot ×3 and better containers | `world_loot.json` |
| Event PT ×3 on maps | `event_pt.json` |
| Handbook pages and their rewards reworked | `handbook_redesign.json` |

## Proof-of-concept systems

More solid than the aids above, and meant to grow into real features, but still provisional:

- **Dorm**: ten ships a floor, training on both floors, comfort that keeps raising EXP, rest EXP by level, bigger food storage (`dorm_plus.json`).
- **Shop by rotation**: the packs of the rotation's period free or for gems, no duplicates, the rest hidden (`shop_scheme.json`). Its final shape belongs to the pending progression stage.
- **Static bots**: 450 made-up commanders (`bot_census.json`) with names, levels and fleets of their own, so that a server for one player has company. The 1,229 fleets go from a beginner's to the ones that led the exercises of each year, and their strength was measured in the game's own combat. They are fixed: nothing in them grows or learns. Each system below uses them when its file is on:
  - **Exercises** (`exercise_bots.json`): the 450 are rivals in a season of their own. They fight each other, win and lose, change fleets at every refill of the attempts and fill all the ranks, the strongest at the top. A win also counts for up to two attempts that ran out unused, so a few exercises a day keep the place a fleet deserves.
  - **Your guild** (`guild_bots.json`): up to 59 members with names of their own that donate, chat, do missions, send fleets to the operations' missions with you, fight their boss battle by battle and lend two ships each for it. They join the guild you create.
  - **Guilds to see** (`bot_guilds.json`): twelve guilds of bots on the join page and in its search. They don't answer applications.
  - **META Showdown alone** (`world_boss.json`): bosses of other commanders to assist on, some of them of your own guild's members, and support from the bots of whoever is asked.
- **Values where the game's data has none**: missile and air raid damage, Monopoly boards, event commissions (`map_strikes.json`, `monopoly.json`…). What map boxes and chests give, Puzzle Connect's fragments, the inn's bubbles and the Mall's staff are the engine's own estimates now, on for everyone.

## Infrastructure

- **Server clock**: the server's day can start at any hour of any time zone (`server_clock.json`); the game follows it.
- **Log files**: one file a day, rotated by size and pruned by age (`server_log.json`).
- **Local CDN** (`local_cdn.json`, see `local_cdn.example.json`): serves patched bundles to the game, a file with the table changes the game reads at start-up, the art of the active rotation, a mirror of what the official CDN served and the bundles of a client's own files folder. A rotation change then reaches the game with nothing rebuilt on the client side. The bundles are in the client pack's repository.
- `belfast client-tables` lists what a client must read to match the server.
- `belfast shop-reset` and `belfast meta-dedupe` are maintenance commands (run them with the server stopped, after a backup).

## Testing status

| | Rotations |
|---|---|
| **Played by the maintainer** on a live install | December 2023 – May 2024 (`r05`), the whole content, and part of May 2024 – August 2024 (`r06`), with an earlier client (9.3.397); August 2026 – December 2026 (`r13`), tested, with 9.4.82; December 2026 (`r14`), tested, with 9.4.85 |
| **Tested by automated agents** | all 19, with the EN client 9.4.85. An automated player that runs the game's own scripts opened every page, every entry of the event bar and every button of every rotation, with a new commander and with one that had been playing: each leads to its own event. It played the stages of `h01`, `h02`, `h04` and `h05` to their bosses, the minigames, Operation Siren's story and the dorm, and compared the game before and after logging in again. An emulator walkthrough guided by the game itself took a picture of every page and entry (the ones in this file). Protocol tests run each rotation, and checks verify that every page has a screen and that every shop, pass and banner of a rotation belongs to it. |
| **Pending or barely tested** | the full playthrough (maps to the end, every page's rewards) by a person of `r01` – `r04`, `r06` – `r12` and the historical ones. |

## What is not included

- **Maps that could not be rebuilt**: Fight On, Royal Maids! (Part 3) (October 2022) and Winter Pathfinder (January 2023) are in their rotations without their maps: no chapter data for them was found in the client (9.3.397, 9.4.82 or 9.4.85) nor in the public history of the game's data. Their other pages work.
- **Parts of 2022's events whose screens are in no source, or in Chinese only**: Manjuu Creamery, Manjuu Yoyo, the fireworks workshop and the April Fools' Day of 2022.
- **Reruns that only exist in the War Archives**: the 2023 – 2024 reruns of Mirror Involution, Upon the Shimmering Blue, Tower of Transcendence, Virtual Tower, Abyssal Refrain, Rondo at Rainbow's End, Pledge of the Radiant Court, Aquilifer's Ballade and Violet Tempest, Blooming Lycoris have no chapters of their own in the client: they are played in the rotation of their first run and from the War Archives.
- **Pages without a screen anywhere**: the ones of Visitors Dyed in Red and Visitors from Another Dimension (2018), whose missions are in the Missions screen, and a Lunar New Year page of 2023.
- **Popularity election stages**: the game shows one stage at a time, so each rotation opens a single stage.
- **Art of a later run**: the client keeps only the last run of a screen, so some pages show the dates or the "Rerun" label of a later run. Where an English original existed (older client versions, asset archives, wiki files) it was put back; a few screens keep the official art of another region because no English version was found (the Manjuu race of 2022, Manjuu Tower, Special Invitation, the main page of Little Academy, the Manjuu Cake Tower title).

## Getting started

- **From a PC with nothing to the game**: [INSTALL-CLIENT.md](INSTALL-CLIENT.md) — what is needed, this branch and its binary, the client pack, the emulator, the game, the gateway and the first download. It was followed step by step on a new Android instance.
- **The server's own options** (ports, backups, the version pin, `doctor`, the game's own login accounts): [INSTALL.md](INSTALL.md).

Then:

1. Read the start-up log: each layer feature prints whether it is on.
2. Pick a rotation: `belfast events list`, then `belfast events use <identifier>` with the server stopped, and start it again. **Start with `r05`, `r06`, `r13` or `r14`**, the ones the maintainer has played; only automated players have gone through the others (see [Testing status](#testing-status)).
3. The server folder plays as the vanilla profile. To play with other values, choose a profile in `data/EN/server/profile.json`: `custom` (every multiplier at 1, ready to tune) or one of your own with the switches you want on, then `belfast profile use <name>` with the server stopped and start it again. See [Profiles](#profiles).

## Branches and releases

| Branch | What it is |
|---|---|
| `single-player` | This setup as last released (the default branch); releases are tagged `vYYYY.MM.N`, and the client pack has the same tag |
| `dev` | This setup being worked on; layer pull requests go here |
| `core` / `core-dev` | The engine alone, released and being worked on; engine pull requests go to `core-dev` |

See [CONTRIBUTING.md](CONTRIBUTING.md) for how a change gets in.

## Acknowledgements

- [catgirl-systems/belfast](https://github.com/catgirl-systems/belfast): the original server.
- [vermilion10/belfast](https://github.com/vermilion10/belfast): an engine behavior we implemented after studying their work; see the engine's README.
- The community wikis (EN, JP and CN) and the public archives of the game's data, for the mechanics and the event history this branch rebuilds.

## License

GNU General Public License v3.0, as upstream. See [LICENSE](LICENSE).

This is an unofficial, fan-made project, not affiliated with or endorsed by the developers or publishers of Azur Lane. The game's names and data belong to their owners. It comes without support or warranty.

Contributions: [CONTRIBUTING.md](CONTRIBUTING.md). Security problems: [SECURITY.md](SECURITY.md).
