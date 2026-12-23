# Unreleased

On `dev`, not released yet · engine: [unreleased](../engine/unreleased.md) · EN client 9.4.85 (game 9.4.3) · previous: [v2026.12.10](v2026.12.10.md)

This file becomes the next version's when it is released.

## Fixed

- **Event bosses that could not be fought.** The boss battles of Reflections of the Oasis (March 2023) and Spring Auction Adventure (February 2026) said the event had already ended while it was open in its rotation: the client's own tables close their battle time once the official run is over, and the rotation only moved the ones that still had a date.
- **The rules of Fei Yuen's Great Adventure** (February 2026) explained how to split a watermelon: the client wrote the rules of a later minigame over them. They are the ones the EN client had while the event ran (`table_overrides.json`).
- **`belfast events check`** said the screens of three minigames were missing (r01, r02 and r08) when the game has them under another name.
- **The outfits of an event are in the shop's Limited page** while its rotation is on, and "Rental Outfits" of To You, My Hero is no longer empty and stays on the events bar after January. The rest stays on sale, in Popular.
- **The Shipbuilding Support Tickets of The Fool's Scales** (r03) build in its own banner. They were for the pool of another event, where the game spent one event's tickets and the server the other's.
- **The banners of Dreamwaker's Butterfly, Inverted Orthant, Khorovod of Dawn's Rime and Daedalian Hymn** (h02 to h04) are open, with the ships and rates of the time, and take the Shipbuilding Support Tickets those events give.
- **The missions of Turmoil in the Ninja Castle**, in the rotation that has it, pay the UR vouchers its shop takes: the 105 of its first run bought nothing there. And the Tactical Simulation missions of the island pay tickets of the outfit draw that is open.
- **The Emergency Module Development raid is open while its missions are.** Every rotation that brings the list of missions asked for a raid the game keeps with the dates of its last official week, so with `daily_raids.json` off, as it comes, it was closed in the server and in the game. The same for the island's own events: the rewards of Tactical Simulation (April 2026) and the seven days of Core Sync (June 2026).
- **The Handover Permits of an event** last until the event closes in its rotation, not until the date of its official run.
- **Every rotation rents the outfits of its own time**, for one voucher each, the one the game counts, which the log-in missions of its events give. The game forgot the dates of the older ones: they come from the public history of its tables and from the official notices of the time. Taihou's "Sweet Time After School" is back for A Text From Taihou.
- **A guild founded with the game open is no longer empty.** The bots joined it in the server and the game kept showing one member, without their chat, donations or mission, until logging in again. They join in front of the commander, right after the guild is made, and what they do from then on shows.
- **The Commander Level Boost Pack** raised the level behind the game's back: the screen stayed on the old one, with everything the new level opens closed, until the next login. The level comes in the pack's mail and goes up when it is claimed, as in the official game.
- **The outfits sold in a pack of their own** (To You, My Hero) showed as owned with the purchase and vanished at the next login until the mail they waited in was claimed. They are the commander's at once, without a mail. A mail from before still gives its outfit.
- **The month's Specialized Cores** went back to 0 in the commission panel by logging in again, with the monthly cap lifted (`specialized_cores.json`). The cap is lifted, not the count.
- **An SP stage closed after its first win, and Hard maps after the third, until logging in again**, with the daily quotas lifted (`map_quotas.json`): the server let the fleet sortie, but the game counted its own wins against its own tables, which also cut the multiple sorties there. The game now gets a quota of 999 for both, and the server tells it the day's wins, so that what is left is the same after logging in again. With the option off, the official quotas stay on both sides.
- **The three stars of a stage repeated before it was cleared** (`clearing_mode_anytime`) showed only after logging in again: after multiple sorties the game kept the ones it had counted itself.
- **The bosses of the campaign say all the Energy Fragments they pay.** With the event of Dangerous Inventions Incoming! on, a boss pays them for its points page and for its puzzle page, and the game listed only the first before the battle: 60 of the 100 of 3-1.
- **The guild's bots in the island's friend list** answer like any other player: their cards have their name and take a like a day and a rating a week, a friend request is sent (they never answer one) and their island doesn't permit visitors. All of it said "Invalid Input".
- **The guild's bots take part in the missions of an operation**, not only in its boss. They looked for a mission under way every five minutes, and with fast timers one lasts seconds, so the commander always did them alone. They join the operation as it starts and send a fleet to a mission together with the commander's, one more in each dispatch window; they still start none. **The missions pay more for it**, as in the official game: with the guild's ships they end as a Flawless Operation, which has a reward of its own, and their nodes succeed. The commander alone got neither.
- **The META bosses the bots share** (`world_boss.json`, `bot_bosses`) were told to the game only at the login: the ones that came while playing never showed, and one already fought, which the game takes off its list, was back at the next login. They come as they appear, and a fought one doesn't come back. After a long absence the list is full instead of holding a single boss.
- **Claiming some of the free packs left a notice that no button closed.** The game draws a pack's box in "Purchase complete", and the Lucky Bags of 2018 to early 2023 have none it can draw. The notice shows what their card shows.
- **A pack of another time in a rotation's shop**: it also sold whatever came out on the date its window opens, such as a Tempesta Building Pack of October 2026 in r02. Each pack is sold in the rotation it came out in.
- **The guild's bots fight the operation's boss as soon as it appears** and leave it one battle from the end, any battle, now that its bar is counted in points and grows with everyone who took part (`boss_leave_hp_percent` in `guild_bots.json`: that percentage, and never more than any battle takes).
- **META Showdown stays open after 2027-03-10**, when the last season of this client ends (`table_overrides.json`). With no season running the game closes it, and the Dossier of the past ones with it. Le Terrible META stays until a client brings the next one. With `world_boss.json` on, its bosses rotate from that day as before.

## Engine

The daily missions already claimed no longer come back after logging in again ([#4](https://github.com/Narux722/belfast-chronicle/issues/4)), a commander plays from one place at a time, the stages of chapters 14 to 16 that could not be won have their enemies, their bosses and their night, and the prizes that stayed useless in the depot are given as what they are: [unreleased](../engine/unreleased.md).

## Upgrading

- **Ships and the commander level up at half the pace of before in the campaign and the events.** That is the official game: the server gave twice the EXP by mistake (see the engine's notes). To keep the old pace for the ships, set `"enabled": true` and `"ship_exp_multiplier": 2` in `exp_rates.json` and start the server again; for the commander, double the `commander_exp_multiplier` of that file. `ship_exp_multiplier` is new, 1 by default, and also reaches the Daily Raids and Operation Siren, whose EXP was right.

The rest, to be written with the release.
