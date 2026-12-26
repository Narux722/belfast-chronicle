# Belfast Chronicle

**The history of [Azur Lane](https://en.wikipedia.org/wiki/Azur_Lane)'s English server, playable again, for one player.**

A private server, written in Go, with 408 events in 20 rotations: from the opening of the English server in August 2018 to December 2026, each event with the maps, shops, banners, missions, prizes and screens of the days it came out.

## Which branch do I want?

| I want to play with… | Branch | What it needs |
|---|---|---|
| **the official game, as the store gives it** | **[`core`](https://github.com/Narux722/belfast-chronicle/tree/core)**, *not this one* | the official client and nothing else: [how to install it](https://github.com/Narux722/belfast-chronicle/blob/core/INSTALL.md) |
| **the history of the game**, with everything this page describes | **`single-player`** (this branch) | the official client **and the client pack**, which the server gives the game the first time it opens: [how to install it](INSTALL-CLIENT.md) |

`core` is a complete server, not a part of this one: the campaign, Operation Siren, the dorm, the island, the guild, Private Quarters, and the events of the client's own calendar, as the official server runs them. Nothing of the game is modified to play on it.

**Don't play this branch with an unmodified client.** The game reads its events, shops, prices and dates from tables of its own. The rotations change them on both sides, and a client without the pack would show one thing while the server does another.

## Contents

- [The rotations](#the-rotations)
- [How it was rebuilt](#how-it-was-rebuilt)
- [What is on from the start](#what-is-on-from-the-start)
- [Making it yours: profiles](#making-it-yours-profiles)
- [Switches that are off](#switches-that-are-off)
- [How far it was tested](#how-far-it-was-tested)
- [What is missing](#what-is-missing)
- [Installing and updating](#installing-and-updating)
- [Branches and releases](#branches-and-releases)
- [Acknowledgements](#acknowledgements)

## The rotations

A **rotation** opens every event of one stretch of the game's history at once: its maps, its pages, its towns and mini-games, its construction banners, the packs, outfits and cruise pass of its time. They follow the English calendar one after the other, and an event is in the rotation of the day it first came out.

- Changing rotation is one command, `belfast events use <id>`, and a restart. Each keeps its own progress: leave one, come back months later, and it is where you left it.
- An event goes day by day from the moment you choose its rotation, as it did in the official game: the log-ins, the phases of the missions, the stages of the mini-games, the weeks of the cruise pass. To have every day open from the first one, there is a [switch](#switches-that-are-off).
- A rotation lasts a year from the day you choose it (`duration_days` in `event_rotation.json`), whatever its events lasted then, and choosing it again starts another year without losing anything.
- An event that ran more than once is played as it was in its first run: its stages, prices, prizes and rates. What a rerun added (a ship, a stage, a mini-game) is in the rotation of the day it was added.
- Juustagram, the outfits for rent and for sale, and the campaigns that ran beside the events (3x Core Data, Rapid Training, the research catch-ups) follow the rotation too.

| Id | Period | Events | The big ones |
|---|---|---|---|
| `r01` | August 2018 – April 2019 | 26 | Visitors Dyed in Red, Fallen Wings, Neptunia, Divergent Chessboard, Crimson Echoes, Winter's Crown |
| `r02` | April 2019 – December 2019 | 46 | Ink-Stained Steel Sakura, Kizuna AI, Scherzo of Iron and Blood, Iris of Light and Dark, Ashen Simulacrum, Empyreal Tragicomedy, hololive |
| `r03` | December 2019 – November 2020 | 53 | Swirling Cherry Blossoms, Northern Overture, Microlayer Medley, Skybound Oratorio, Aurora Noctis, Dreamwaker's Butterfly, Universe in Unison |
| `r04` | November 2020 – April 2021 | 23 | Vacation Lane, Inverted Orthant, Khorovod of Dawn's Rime |
| `r05` | April 2021 – November 2021 | 33 | Daedalian Hymn, Mirror Involution, THE iDOLM@STER, Upon the Shimmering Blue, The Flame-Touched Dagger, SSSS |
| `r06` | December 2021 – June 2022 | 25 | Tower of Transcendence, Abyssal Refrain, Virtual Tower, Rondo at Rainbow's End, Pledge of the Radiant Court |
| `r07` | July 2022 – November 2022 | 20 | Aquilifer's Ballade, Operation Convergence, Violet Tempest, Blooming Lycoris |
| `r08` | November 2022 – May 2023 | 27 | Ryza, Parallel Superimposition, Revelations of Dust |
| `r09` | May 2023 – September 2023 | 17 | Confluence of Nothingness, Anthem of Remembrance, The Fool's Scales |
| `r10` | September 2023 – December 2023 | 14 | Effulgence Before Eclipse, Tempesta and the Fountain of Youth, Senran Kagura |
| `r11` | December 2023 – May 2024 | 16 | Light-Chasing Sea of Stars, Snowrealm Peregrination, Heart-Linking Harmony |
| `r12` | May 2024 – August 2024 | 10 | Light of the Martyrium, Interlude of Illusions, Windborne Steel Wings |
| `r13` | August 2024 – November 2024 | 7 | Whence Flowers Bear No Fruit, Ode of Everblooming Crimson, Tempesta and the Sleeping Sea |
| `r14` | November 2024 – April 2025 | 19 | To Love-Ru, Substellar Crepuscule, Paradiso of Shackled Light |
| `r15` | April 2025 – August 2025 | 12 | Toward Tulipa's Seas, A Rose on the High Tower, Yumia |
| `r16` | August 2025 – December 2025 | 14 | Secrets of the Abyss, A Dance for Amahara Above, Tempesta and Islas de Libertád, DATE A LIVE |
| `r17` | December 2025 – April 2026 | 14 | A Note Through the Firmament, Springtide Inn Online, The Vagabond's Recruitment Plan |
| `r18` | April 2026 – August 2026 | 11 | Vacation Lane – Beachside Brilliance, Alliance Before the Hagiobull, Miracle by Midnight |
| `r19` | August 2026 – December 2026 | 15 | Depths of the Astrarium, Tales of the Paranormal, Tempesta and the Corridor of Fog |
| `r20` | December 2026 | 6 | To You, My Hero |

`belfast events show <id>` lists every event of a rotation. Below, each one with its events and its screens in the game:

<details><summary><b>r01</b> · August 2018 – April 2019</summary>

- **Main events**: Strive, Wish and Strategize (Sep 13), Visitors Dyed in Red (Sep 30), Fallen Wings (Oct 26), Visitors from Another Dimension, the collaboration with Neptunia (Nov 22), Operation Divergent Chessboard (Dec 13), Crimson Echoes (Jan 10), The Pursuit of Graf Spee (Jan 31), The Solomon Ranger (Feb 14), Winter's Crown (Feb 21), Prelude under the Moon (Mar 14).
- **Other events**: Summer Offensive?; Back to School; Moon Rabbit Enchanted by the Moonlit Night, with its dice; Sea Star on Shore; Stardust; Halloween and Witches' Eve; Tea Time, with its puzzle; Class Z-23 Sensei; the Holy Night Festival of Love and Peace; the New Year and the Lunar New Year of 2019, with Fu Shun's Great Adventure and the board of the festival; the Flower Festival; A Foreign Idol?.
- No Ultra Rare ship had come out yet: the first one is in `r03`.

![The event pages and screens of August 2018 – April 2019](https://raw.githubusercontent.com/Narux722/belfast-client-pack/main/images/rotations/2018-08_2019-04.jpg)

</details>

<details><summary><b>r02</b> · April 2019 – December 2019</summary>

- **Main events**: Ink-Stained Steel Sakura (Apr 11), Virtual Connection Synchronicity, the collaboration with Kizuna AI (Apr 26), Scherzo of Iron and Blood (May 23), Glorious Battle (Jun 20), Iris of Light and Dark (Jun 27), Ashen Simulacrum (Jul 31), Empyreal Tragicomedy (Sep 11), Crosswave (Sep 26), The Enigma and the Shark (Oct 23), Looking Glass of Fact and Fiction, the collaboration with hololive (Nov 27).
- **Other events**: Akashi's Fanbook; One Small Promise; Science Rules!; Monthly Manga Javelin; Approaching Storm; the 1st anniversary and Superstar of the Blue Seas; the Summer Festival, with its shrine and its stands; the popularity poll of 2019; Empyreal Presage; Headquarters Mobilization; Would you like a Mooncake?; The War God's Return; Best Wishes to Azur Lane!; Sweets Sanctuary and Manjuu Manufactory; The Warrior's Special Training; Operation: Christmas!, and a dozen pages of missions and drawing books.

![The event pages and screens of April 2019 – December 2019](https://raw.githubusercontent.com/Narux722/belfast-client-pack/main/images/rotations/2019-04_2019-12.jpg)

</details>

<details><summary><b>r03</b> · December 2019 – November 2020</summary>

- **Main events**: Swirling Cherry Blossoms (Dec 26), Crescendo of Polaris (Feb 13), Northern Overture (Feb 27), Microlayer Medley (Mar 26), The Way Home in the Night (May 7), Skybound Oratorio (Jun 11), Aurora Noctis (Aug 6), Stars of the Shimmering Fjord (Sep 3), Dreamwaker's Butterfly, with the first Ultra Rare ship (Sep 17), Counterattack Within the Fjord (Oct 2), Universe in Unison (Oct 29), Sundered Blue (Nov 12).
- **Other events**: the bosses of Fight On, Royal Maids! and Air Raid Drills with Essex; the Calls to Arms of the year (Dawning Ceremony, Northern Front, Under the Mist, Skybound Prelude, Nocturne Before Nightfall, Dreams of the Beginning); the New Year and the Spring Festival of 2020; Manjuu Plaza and the Manjuu Celebration Plaza, with the Manjuu Chronicles; Manjuu Grand Prix; the 2nd anniversary; Night of Sweet Magic; the research catch-ups of Neptune and Izumo.

![The event pages and screens of December 2019 – November 2020](https://raw.githubusercontent.com/Narux722/belfast-client-pack/main/images/rotations/2019-12_2020-11.jpg)

</details>

<details><summary><b>r04</b> · November 2020 – April 2021</summary>

- **Main events**: Vacation Lane, the collaboration with Dead or Alive Xtreme Venus Vacation (Nov 26), Inverted Orthant (Dec 29), Khorovod of Dawn's Rime (Feb 25).
- **Other events**: Combat Preparation: Iron Blood; Enchanting Snowy Night; the New Year Food Festival; Manjuu Pizzeria; the Lunar New Year of 2021, with Ying Swei's Spring Travels and U-410's Special Training; Manjuu Manufactory; Call to Arms: Northern Parliament; the Lantern Festival; The Cutest Companions!; the research catch-ups of Roon, Saint Louis and Ibuki.

![The event pages and screens of November 2020 – April 2021](https://raw.githubusercontent.com/Narux722/belfast-client-pack/main/images/rotations/2020-11_2021-04.jpg)

</details>

<details><summary><b>r05</b> · April 2021 – November 2021</summary>

- **Main events**: Daedalian Hymn with Call to Arms: Sardegna Empire (Apr 22), Mirror Involution with Manjuuland (May 27), Azur Anthem, the collaboration with THE iDOLM@STER (Jul 22), Upon the Shimmering Blue with Floating Funland (Sep 16), The Flame-Touched Dagger (Nov 11), World-Spanning Arclight, the collaboration with SSSS.Gridman and SSSS.Dynazenon (Nov 25).
- **Other events**: Young Tactician's Learning Log; Call to Arms: Eagle Union with Silver Archives; Manjuu Creamery; Soar Fledgling Wings!; Hatsuharu in the Limelight; Vacation Offensive!; Sengoku War-Band!; Juju Wrangler; Cup Ramen Connoisseur; Call to Arms: Sakura Empire; Luck of the Draw; Fluttering Fanfare; Port Eating Contest; the popularity poll of 2021; Black Friday 2021; four research catch-ups and the first cruise pass.

![The event pages and screens of April 2021 – November 2021](https://raw.githubusercontent.com/Narux722/belfast-client-pack/main/images/rotations/2021-04_2021-11.jpg)

</details>

<details><summary><b>r06</b> · December 2021 – June 2022</summary>

- **Main events**: Tower of Transcendence with Tonic and Tea (Dec 29), Joint Battle: Mystery Investigation with the Lunar New Year of 2022 (Jan 27), Abyssal Refrain (Feb 24), Virtual Tower (Mar 24), Rondo at Rainbow's End with Tales From the Count's Castle (Apr 28), Pledge of the Radiant Court with the anniversary's plaza (May 26), Angel of the Iris (Jun 30).
- **Other events**: Call to Arms: Iron Blood (both of them); Call to Arms: Northern Parliament with Darkness Within Dawn; Band of Bulins; Sugary-Sweet Käsekuchen; Call to Arms: Royal Navy with Letters and Travels; A Cookie For Mew!; Splendorous Debut; the Augment Modules Support Plan; the first Commission Exchange Plan; four research catch-ups and the cruise pass of February 2022.

![The event pages and screens of December 2021 – June 2022](https://raw.githubusercontent.com/Narux722/belfast-client-pack/main/images/rotations/2021-12_2022-06.jpg)

</details>

<details><summary><b>r07</b> · July 2022 – November 2022</summary>

- **Main events**: Aquilifer's Ballade (Jul 28), Operation Convergence (Aug 18), Manjuu Campus with Violet Tempest, Blooming Lycoris (Sep 15).
- **Other events**: Call to Arms: Sardegna Empire with Splendorous Invitation; Charge! My Trusty Steeds!; Manjuu Fast Food; Call to Arms: Sakura Empire with Tranquil Sea, Distant Thunder; Manjuu Ice Cream; A Magnificent Banquet; Akashi's Gratitude; Rising of the Ship Heroes!; The Pursuit of Little Spee; Fight On, Royal Maids! (Part 3) with Halloween Hijinks; Black Friday 2022; two research catch-ups and the cruise pass of August 2022.

![The event pages and screens of July 2022 – November 2022](https://raw.githubusercontent.com/Narux722/belfast-client-pack/main/images/rotations/2022-07_2022-11.jpg)

</details>

<details><summary><b>r08</b> · November 2022 – May 2023</summary>

- **Main events**: The Alchemist and the Archipelago of Secrets, the collaboration with Atelier Ryza (Nov 24), Parallel Superimposition (Dec 22), Revelations of Dust (Feb 23).
- **Other events**: Call to Arms: Sea of Stars with Causality Transposition; Vacation Resort, with its hot spring; Spring Festival Banquet Prep; Happy Lunar New Year 2023 with Winter Pathfinder; Spring Breeze Leisure; Sweet Workshop; Call to Arms: Royal Navy with The Queen's Ordinary Day; Frostfall; One-Punch! Bulin!; Big Lessons for the Little Lady; Butt Battle, with Tamaki and Luna; Call to Arms: Iron Blood with The Weaver's Omen; four research catch-ups and the cruise pass of December 2022.

![The event pages and screens of November 2022 – May 2023](https://raw.githubusercontent.com/Narux722/belfast-client-pack/main/images/rotations/2022-11_2023-05.jpg)

</details>

<details><summary><b>r09</b> · May 2023 – September 2023</summary>

- **Main events**: Confluence of Nothingness (May 25), the rerun of World-Spanning Arclight, with what it added (Jul 20), Anthem of Remembrance (Aug 3), The Fool's Scales (Aug 17).
- **Other events**: Pristine Leaves, Rich Warmth with Uncharted Summer; Golden Conductor; Passionate Confession Practice; Soaring Apsaras; Reflections of the Oasis; May Life Soar Anew; Víla of the Crystal Lake; the outfit, frame and catch-up pages and the cruise pass of the period.

![The event pages and screens of May 2023 – September 2023](https://raw.githubusercontent.com/Narux722/belfast-client-pack/main/images/rotations/2023-05_2023-09.jpg)

</details>

<details><summary><b>r10</b> · September 2023 – December 2023</summary>

- **Main events**: Effulgence Before Eclipse (Sep 14), Tempesta and the Fountain of Youth (Oct 26), The Ninja Scrolls: Azur Flash, the collaboration with Senran Kagura (Nov 23).
- **Other events**: A Different Dance; High-Speed Raceway; Tempesta's Secret Shipyard; A Bump in the Rainy Night; Black Friday 2023 with its gift packs; the popularity poll of 2023; the outfit and frame pages and the cruise pass of October 2023.

![The event pages and screens of September 2023 – December 2023](https://raw.githubusercontent.com/Narux722/belfast-client-pack/main/images/rotations/2023-09_2023-12.jpg)

</details>

<details><summary><b>r11</b> · December 2023 – May 2024</summary>

- **Main events**: Light-Chasing Sea of Stars (Dec 21), Snowrealm Peregrination (Feb 29), Heart-Linking Harmony (Apr 25).
- **Other events**: New Year 2024; Spring Festive Fiasco; Valentine's Day 2024; The Bard's Poem; the Monopoly board; From Zero to Hero; Spider Lily's Redolence; Sharing Sweet Slumbers; the outfit magazines, two research catch-ups, the liner's sign-in and the cruise pass of the period.

![The event pages and screens of December 2023 – May 2024](https://raw.githubusercontent.com/Narux722/belfast-client-pack/main/images/rotations/2023-12_2024-05.jpg)

</details>

<details><summary><b>r12</b> · May 2024 – August 2024</summary>

- **Main events**: Light of the Martyrium (May 21), Interlude of Illusions (Jul 25), Windborne Steel Wings (Aug 15).
- **Other events**: Today's Conducting Practice; Invitation to Jade Seas; Welcome to Little Academy; Baker of Heart into Sweets; Voltage Rising; the Rupprecht research catch-up, the outpost tasks and the cruise pass of the period.

![The event pages and screens of May 2024 – August 2024](https://raw.githubusercontent.com/Narux722/belfast-client-pack/main/images/rotations/2024-05_2024-08.jpg)

</details>

<details><summary><b>r13</b> · August 2024 – November 2024</summary>

- **Main events**: Whence Flowers Bear No Fruit (Aug 29), Ode of Everblooming Crimson (Sep 12), Tempesta and the Sleeping Sea (Oct 24).
- **Other events**: Joyous Moments with Sirius; Black Friday 2024 with its shop, missions and packs; the outfit pages and the cruise pass of the period.

![The event pages and screens of August 2024 – November 2024](https://raw.githubusercontent.com/Narux722/belfast-client-pack/main/images/rotations/2024-08_2024-11.jpg)

</details>

<details><summary><b>r14</b> · November 2024 – April 2025</summary>

- **Main events**: Dangerous Inventions Incoming!, the collaboration with To Love-Ru Darkness (Nov 21), Substellar Crepuscule (Dec 19), Paradiso of Shackled Light (Feb 27).
- **Other events**: the year-end festivities of 2024; Spring Fashion Festa, with its Lantern Festival quiz; Valentine's Day 2025 and its mini-game; Letters from Valley Hospital; The Bulin Brigade in: Down with the Megacorp!; two research catch-ups, the collection pages and the cruise pass of the period.

![The event pages and screens of November 2024 – April 2025](https://raw.githubusercontent.com/Narux722/belfast-client-pack/main/images/rotations/2024-11_2025-04.jpg)

</details>

<details><summary><b>r15</b> · April 2025 – August 2025</summary>

- **Main events**: Toward Tulipa's Seas (Apr 24), A Rose on the High Tower (May 20), The Alchemist and the Tower of Horizons, the collaboration with Atelier Yumia (Jul 24).
- **Other events**: the holiday villa; Little Ruler of the Abyssal Kingdom; Illusory Drifters, the collaboration with BLACK★ROCK SHOOTER; The Neon City Investigator; The After-School Wait; the Kearsarge research catch-up, the outfit pages and the cruise pass of the period.

![The event pages and screens of April 2025 – August 2025](https://raw.githubusercontent.com/Narux722/belfast-client-pack/main/images/rotations/2025-04_2025-08.jpg)

</details>

<details><summary><b>r16</b> · August 2025 – December 2025</summary>

- **Main events**: Secrets of the Abyss (Aug 14), A Dance for Amahara Above (Sep 12), Tempesta and Islas de Libertád (Oct 23).
- **Other events**: DATE A LANE, the collaboration with DATE A LIVE; An Encounter Beneath Clear Skies, the collaboration with DanMachi; Memories in Echo; Black Friday 2025; the popularity poll of 2025; the Expo ticket tasks, two research catch-ups and the cruise pass of the period.

![The event pages and screens of August 2025 – December 2025](https://raw.githubusercontent.com/Narux722/belfast-client-pack/main/images/rotations/2025-08_2025-12.jpg)

</details>

<details><summary><b>r17</b> · December 2025 – April 2026</summary>

- **Main events**: A Note Through the Firmament (Dec 18), Springtide Inn Online (Feb 26), The Vagabond's Recruitment Plan (Mar 26).
- **Other events**: the year-end festivities of 2025; A Note Through the Firmament – Final; Light & Shadow Fashion Shoot!; Spring Auction Adventure with Operation Valentine; New Year's Warmth; the island's Tactical Simulation; the poll's results, the collection pages and the cruise pass of the period.

![The event pages and screens of December 2025 – April 2026](https://raw.githubusercontent.com/Narux722/belfast-client-pack/main/images/rotations/2025-12_2026-04.jpg)

</details>

<details><summary><b>r18</b> · April 2026 – August 2026</summary>

- **Main events**: Vacation Lane – Beachside Brilliance (Apr 17), Alliance Before the Hagiobull (May 20), Miracle by Midnight (Jun 25).
- **Other events**: the anniversary of 2026; The Budding Guardian; The Young Recluse's Treasure Hunt; Guardian Fae of the Mangroves; An Android's Journey, the collaboration with NieR:Automata; Authentic Horror Story: Escape from White Night Manor!; a research catch-up and the cruise pass of the period.

![The event pages and screens of April 2026 – August 2026](https://raw.githubusercontent.com/Narux722/belfast-client-pack/main/images/rotations/2026-04_2026-08.jpg)

</details>

<details><summary><b>r19</b> · August 2026 – December 2026</summary>

- **Main events**: Depths of the Astrarium (Aug 13), Tales of the Paranormal (Sep 8), Tempesta and the Corridor of Fog (Oct 22).
- **Other events**: The Big Shot's Proclamation; The Strict Maid Isn't So Strict; It's Showtime! Angels' Azur Stage, the collaboration with 2.5 Dimensional Seduction; Black Friday 2026; The Transfer Student of Veritas Academy; Emergency Module Development; the research catch-up and the cruise pass of the period.

![The event pages and screens of August 2026 – December 2026](https://raw.githubusercontent.com/Narux722/belfast-client-pack/main/images/rotations/2026-08_2026-12.jpg)

</details>

<details><summary><b>r20</b> · December 2026</summary>

- **Main event**: To You, My Hero (Dec 16), with its race, its magazine and Le Fantasque's Romantic Journey.
- **Other events**: Call to Arms: Black Sun with Prelude of the Entombed (Dec 10); the year-end festivities of 2026, with the shrine of the winter festival (Dec 24); Yorktown's missions in Private Quarters; the Admiral Nakhimov research catch-up and the current cruise pass. What the game adds next goes here until its period closes.

![The event pages and screens of December 2026](https://raw.githubusercontent.com/Narux722/belfast-client-pack/main/images/rotations/2026-12_2026-12.jpg)

</details>

## How it was rebuilt

Practically everything here had to be put together again. The game deletes what is old and keeps one row, one screen and one text of each thing: the ones of the last time it ran.

| What | How much | Where it came from |
|---|---|---|
| Events | 408, with 940 map stages, 103 limited banners and 67 mini-game runs | the English calendar: official notices, the wikis and the game's own tables of each week |
| What the client had deleted | 686 activities, 1,539 missions, 450 stages and 12 polls | the public history of the English tables, back to 2018 |
| Numbers of the first run | stages, enemy levels, stars, prices, missions, construction rates and mini-game prizes | the tables of the week each event came out, and the notices of the day |
| Event screens | 565 that the client no longer has, or has only as a later run left them | 471 from English clients, art dumps and asset lists of those years; the others, the official art of another region with its English text put back from recordings of the English game |
| Mechanics the game no longer explains | portals, harbours, seals, support fleets, dice, boards, draws, coloring books… | the client's own scripts of then and now, the wikis (EN, JP, CN) and measured recordings |

Where no source has a value, the server says so in its code or its data: no gap is filled in silence.

## What is on from the start

A new installation plays with the official balance: prizes, rates, costs, timers and the days of the events are the game's own. On top of the rotations, it comes with a few choices of ours, made for one player. None of them is in `core`, and each one can be turned off:

- **Company** (`exercise_bots.json`, `guild_bots.json`, `bot_guilds.json`, `world_boss.json`). 450 made-up commanders with 1,229 fleets of their own, from a beginner's to the ones that led each year's Exercises. They are your rivals in the Exercises, with a season, wins, losses and ranks; they join the guild you found, donate, chat and fight its operations with you; they have guilds of their own, and META bosses to help with. They are fixed: nothing in them learns or grows.
- **Battle speed** (`client_options.json`): a button in battle goes through x1, x2 and x4.
- **A shop with nothing to pay** (`shop_scheme.json`, `free_packs.json`). The packs of the rotation's time, the Trade License and the gems are free. A real purchase is always refused by the server.
- **A tidy Events panel** (`finished_pages.json`): the reward pages you have claimed whole leave it.

These files are in `data/EN/server`, each with its `"enabled"` switch.

The client pack also brings some comforts of the game itself, with no effect on what you win: the text of the stories at once, menus without their artificial pauses, the prizes of repeated sorties shown together, mini-games that work with a keyboard, and the repairs of what the official client 9.4.88 ships broken.

## Making it yours: profiles

A profile is a set of files that replace the ones of `data/EN/server`. `belfast profile use <name>`, with the server stopped, switches it and copies the database first; a database remembers the profile it is played with.

| Profile | What it is |
|---|---|
| `vanilla` | what comes: the section above |
| `custom` | the same, plus one number for each thing that is won, spent or waited, all at 1. Change a number and it is yours: EXP of the commander, the ships, the skill books and the enhancements; affinity; items of the bosses; event points; loot of Operation Siren and Daily Raids; cost and prizes of the Research Academy; Sync Points of META and its books; score of the Exercises; waits; research ship tasks; limits of the guild shop; the dorm's food |
| your own | `data/EN/server/profiles/<name>/`, with any of the files below copied in |

The game sees the values you choose, not the official ones: the server sends them to it.

## Switches that are off

For who wants another game, or needs to try something fast. They change the pace or the balance, so none is on: copy the file to your profile and set `"enabled": true`.

| What | File |
|---|---|
| Every day of an event open from the first one: log-ins, mission phases, mini-game stages and pass weeks, to play and claim by hand whenever you like | `event_unlock.json` |
| A dorm for one player: ten ships a floor, training on both floors, comfort that keeps raising EXP, bigger food storage | `dorm_plus.json` |
| Gold, oil, guild coins and morale that refill by themselves | `infinite_resources.json` |
| Waits of a few seconds | `fast_timers.json` |
| The stories of the maps, in the campaign and the events, count as seen: they don't play, nothing stops Auto Search or a repeated sortie for them, and they can be read in Memories. **v2026.12.11 comes with this one on**: to see the stories, set `"enabled": false` in its file | `skip_chapter_stories.json` |
| Construction rates | `build_rates.json` |
| EXP, affinity, enhancement, drops and event points | `exp_rates.json`, `affinity.json`, `ship_enhance.json`, `drop_rates.json`, `map_ships.json`, `event_pt.json` |
| Battle speeds up to x8, up to 99 sorties in a row, Clearing Mode on any stage | `client_options.json` |
| Three stars on every win, no daily map quotas, no cap on Specialized Cores | `chapter_stars.json`, `map_quotas.json`, `specialized_cores.json` |
| Research ships without their conditions, a cheaper Research Academy | `blueprint_tasks.json`, `research_redesign.json` |
| Daily Raids every day, more attempts at the guild's boss, more loot in Operation Siren | `daily_raids.json`, `guild_boss.json`, `world_loot.json` |
| Free META summons and more Sync Points | `world_boss.json` |
| Shops that refresh every few minutes, more goods in the general shop | `shop_refresh.json`, `street_shop.json` |
| Handbook pages with other rewards | `handbook_redesign.json` |
| `$ pack <id>` and `$ day` in the world chat: any past pack, and the next server day | `extra_packs.json`, `gm_day.json` |

The server's clock can be set to any time zone (`server_clock.json`): the day changes at the hour you say, and the game follows.

## How far it was tested

| | |
|---|---|
| **By an automated player that runs the game's own scripts** | all 20 rotations, with the client 9.4.88: every page, every entry of the event bar and every button, with a new commander and with one that had been playing; the stages of `r01` to `r06` up to their bosses; the mini-games; the story of Operation Siren |
| **In the game, on an emulator** | every page and every entry of the 20 rotations, looked at one by one (the pictures of this page), and in each of them some of its maps, battles, shops and mini-games played |
| **By a person** | `r11` and `r20`, whole; `r19`; part of `r12` |
| **Before each release** | the tests of the engine and of the rotations, and the comparison of what the game shows with what the server gives |

So all of it opens and is consistent, but nobody has yet played the other rotations from the first map to the last prize. If something is off, an [issue](https://github.com/Narux722/belfast-chronicle/issues) with the rotation and the event is the most useful thing you can send.

## What is missing

- **Mechanics of a few old maps**: the special sortie after the boss of Winter's Crown and the escort of The Convoy (2019), which is a common map with a boss. Every stage can be won without them.
- **Reruns with chapters of their own that the client deleted** (2023 and 2024): those events are played in the rotation of their first run, and in War Archives.
- **Screens in no source**: the fireworks workshop of 2022 and two hidden stories of the Kizuna AI collaboration.
- **Art of another time**: some screens have a text or a button remade from a recording, the karaoke of 2020 is drawn as the one of 2024, and the Wishing Well offers the ships of today in every rotation.
- **One stage of each popularity poll**: the game shows one at a time.
- **English only.** The server has the data of other regions, but the rotations and the pack are the English ones.

## Installing and updating

**[INSTALL-CLIENT.md](INSTALL-CLIENT.md)** goes from a PC with nothing to the game's main screen: the server, the client pack, the emulator, the game and the first download. [INSTALL.md](INSTALL.md) has the server's options in depth: ports, backups, the version pin, log-ins.

**Without an emulator**: [Belfast Native](https://github.com/Narux722/belfast-native) builds the game as a Windows program on your own PC, and it plays on this same server, with the same save.

Once it runs:

1. Pick a rotation, with the server stopped: `belfast events list`, then `belfast events use <id>`. To follow the history from the beginning, `r01`; to begin with one that a person has played, `r11`, `r19` or `r20`.
2. Start the server and read its log: each feature says whether it is on.
3. Open the game. Close it before you stop the server.

The client stays on **9.4.88** (game 9.4.3), the version this data is made for, whatever the official one does: the server answers the game's version check itself.

## Branches and releases

| Branch | What it is |
|---|---|
| `single-player` | this page, as last released (the default branch). Tags `vYYYY.MM.N`; the client pack has the same tag |
| `core` | the server alone, for the official client. Tags `core-vYYYY.MM.N` |
| `dev`, `core-dev` | the same two, being worked on: pull requests go there |

What changed in each version: [CHANGELOG.md](CHANGELOG.md). How a change gets in: [CONTRIBUTING.md](CONTRIBUTING.md). The pack: [belfast-client-pack](https://github.com/Narux722/belfast-client-pack). This repository holds no files of the game.

For whoever builds on it: this branch is `core` plus one optional layer that plugs into it from outside (`go build -tags core` leaves it out), and `belfast client-tables` lists everything a client has to read to match the server.

## Acknowledgements

- [catgirl-systems/belfast](https://github.com/catgirl-systems/belfast): the original server.
- [vermilion10/belfast](https://github.com/vermilion10/belfast): an engine behavior we implemented after studying their work; see the engine's README.
- The community wikis (EN, JP and CN), the public archives of the game's data and art, and the players who recorded the English game year after year. Without them there would be nothing to rebuild from.

## License

GNU General Public License v3.0, as upstream. See [LICENSE](LICENSE).

This is an unofficial, fan-made project, not affiliated with or endorsed by the developers or publishers of Azur Lane. The game's names and data belong to their owners. It comes without support or warranty.

Contributions: [CONTRIBUTING.md](CONTRIBUTING.md). Security problems: [SECURITY.md](SECURITY.md).
