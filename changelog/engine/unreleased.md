# Unreleased

On `core-dev`, not released yet · EN client 9.4.85 (game 9.4.3) · previous: [core-v2026.12.10](core-v2026.12.10.md)

This file becomes the next version's when it is released.

## Fixed

- **Daily missions already claimed came back after logging in again.** The game adds to its list, at zero, every daily the server does not name, and the login only named the ones still to claim: the claimed ones showed as new and could be neither done nor claimed. They now arrive as claimed ([#4](https://github.com/Narux722/belfast-chronicle/issues/4)). The same went for the "Daily Random Missions" row of the UR exchange pages, which read 0/0.

- **A commander could be played from two places at once.** Logging in again, as a guest or with the username tied to the same commander, left the first session connected: it kept playing on what it had read at its own login, and each one wrote over the other. The first is now told it was logged in on another device, as in the official game, and closed before the second goes in; a request it was on finishes first.
- **14-4, 16-3 and 16-4 had no enemies** and could not be won, in either mode. They have their fleets and their boss, and 16-3 and 16-4 their fog of war: the boss comes with the visibility of the fleets, and the support carriers' airstrike destroys the land bases a fleet uncovers.
- **The harbour stages could not be played**: A1 to A3 and C1 to C3 of Ashen Simulacrum, A2, A3, C2 and C3 of Empyreal Tragicomedy, and B1 to B3 and D1 to D3 of A Rose on the High Tower. The game said the harbour had been destroyed as soon as the map opened and only let you withdraw. The harbour has its HP.
- **The bosses of 15-3 and 15-4 never came.** They come one after another, and every stage of chapter 15 opens with the fleets of its own, which make the first clear harder: the Special Aviation Fleets, with enemy air support while one stands, and the ones that guard the way.
- **The opening submarine battle of 16-1 and 16-2** came again and again with a support submarine fleet. It is fought once, and sinking its boss takes one battle off the ones the stage's boss asks for.
- **The night of chapters 14 and 16** and the sea fog of 14-4 are on the map, as in the official game.
- **The missions of The Spiriting-Away Incident?'s minigame** never moved: the game reports them by the mission alone and the server only looked among the commander's own.
- **Prizes that were never usable**: the META Coordinates of Operation Siren's missions, the pigments of June 2023's coloring book, the extra rolls of the Monopoly boards, the Handover Permits of an event's points, the gear design of the daily "Complete 1 Research Project", the Spring Auspices gear skin box and seven sets of furniture, frames and gear. They are given as what they are, and the ones already in the depot are turned into it at login.
- **Prizes the game only showed after logging in again**: the Handover Permits claimed with an event's points, and the coins and Mystery gear parts of the stars of Operation Siren's zones, were answered as items of the depot. What the server keeps and what it answers now come from the same list, whatever the claim.
- **The Red Envelopes of the 2025 Manjuu Resort's log-in** were lost: it pays the ones of the year before, and the server kept them for that one. They go to the resort that is open, as in the game, and the ones lost are there at the next login.
- **Buying in an event's shop took the points from the total earned**, until the next login, in the events whose points are an item (To You, My Hero among them): the map's "Total" and the "Collect a total of N" missions went back by the price.
- **The buff of an event's points page** (Castle of Celebrations: more Affinity from sorties) was gone from the game with the next points earned, until logging in again. What the game is told of an event now is all the login says of it.
- **Akashi's Fire Sale** (Black Friday of 2022 and 2023) counts the rerun outfits bought: its six tiers of prizes never unlocked. The year's lucky bag counts as one, as the notices say.
- **The skin coupon earned** with an outfit or a lucky bag can be claimed at once, not after logging in again.
- **The "What to collect" pages of an event** forgot, after logging in again, what had been obtained and is not kept as such: frames, medals, meowfficers, materials already used.
- **The ship a collaboration gives at the main screen** (Hestia, BLACK★ROCK SHOOTER) counts at once on its "What to collect" page, not after logging in again.
- **An event boss's ranking** keeps the contribution you earned, and lists you with it. It went back to 0 when logging in again.
- **Operation Valentine** (February 2026) opens with your main secretary selected, as in the official game, or with Akashi when she has no medal. It opened with nobody, and the game stayed loading with no way out of its page.
- **"Collect Old Coins" at the Springtide Inn**, touched with nothing to collect, no longer answers "Invalid Input."
- **The Auction's two repeatable missions** (items worth 2 or 5 million in a single auction) repeat. They could be claimed once, stayed on the page as claimable until the next login, and any auction after a good one completed them.
- **The points of the Auction's missions** (41 of them, 34,900 points) went nowhere: its points page stayed at zero.
- **The missions of the Springtide Inn, of the ninja's letters and of Miss Lala's requests** moved only after the next battle, or on logging in again, and not when what they ask for was done.
- **New Year's Warmth**, the secretary's gift of February 2026: from the secretaries' page, the first one of your list sends it to your mailbox, once. It did nothing. The words of the original mail aren't published anywhere: the ones it has are this server's own, and only say who it is from.
- **The Base Camp of Uncharted Summer** gives its benefits at each level: more EXP from sorties and in the Dorm, and shorter lessons in the Tactical Class. The server gave none of them; only the damage, which is the game's own, worked.
- **The Custom Challenge of the event bosses** gives its rewards, one for each of its 33 scores, after the battle that reaches it. It gave none, and its score was the damage dealt. The score is now the official one: how long the battle takes, the ships sunk and the abilities chosen, which matches recordings of the game to within 21 points in 12,000. The page keeps your best score and your last choice of abilities at the next login. Scores of before start from zero: the challenge costs nothing and can be played again.
- **The voucher of A Text From Taihou** (July 2022) did nothing. It is now one of the vouchers the game counts to rent an outfit, and one already in the bag becomes it at the next login.
- **The limited daily raid bonus** (Mystery gear parts, skill books and tech packs) and the Mystery Tech Packs of the level rewards were left out without a word. They are given.
- **The Cognitive Datapacks** of the campaign and the level missions ("Get 3 stars in stage 14-1", "Reach Lv.125 with 1 ship") gave a single Cognitive Array or Chip. They give all they show.
- **Kicking a member of the guild** left it in the count: with the guild full, nobody else could be accepted until logging in again.
- **The guild's log** came upside down at each login, the oldest line on top, while the new ones are added on top.
- **The Bunny Plushie of Sirius's room**, her first reward in the Private Quarters, was kept and not shown until logging in again, and the guide that follows asks to give it to her.
- **A Juustagram chat** keeps the topic it shows when another one unlocks, instead of moving to the new one at the next login.
- **The island's daily supplies** can be taken right after signing in. They stayed hidden until the island was entered again.
- **"Instant Commander Level 70"**, the item of the Commander Level Boost Pack, raises the commander's level when it is given, as the client does with it. It was kept as a counter and did nothing.
- **EXP Data Packs and Game Tickets past their limit** (3,000 T1, 500 T2 and 50,000 tickets) were left out by the game, which says so before a claim, and kept by the server: they came back at the next login. The server stops where the game does.
- **Gear one may only own so many of** (J-class Crown and Angel's Feather, two each), claimed past that limit in several mails at once, turned into Core Data the game only showed after logging in again. The claim answers both.
- **The medals counted from the Archive** (affinity 100, and each faction's ships at a level and total affinity) only moved after a battle or by logging in again. A new ship, a gift, EXP Data Packs, a limit break or the dorm move them at once.
- **A ship lent by an event is yours once the event gives it**, as in the official game: the lent one stays, with everything put into it, in the Archive and free to use at once, and only the event's further prizes are copies. Before, the first prize was a second copy at level 1 and the lent ship left when the event ended. A commander who already has the two keeps both.
- **Missions and medals that waited for the next battle, or the next login**: the missions on skill levels after a lesson ends, the ones on ships owned after building a research ship or receiving one alone, the ones on levels and affinity after the backyard, and the affinity and faction medals after an oath, a gift, the backyard or a new ship. They move with what makes them move. The missions of the events a commander runs at its own time (the Capsule Reruns, the newcomer ones) too.
- **"Register N ships in your Library"**, the missions that open the first research ships, only counted at login. A new ship moves them at once.
- **Meowfficers in the Comf-Fort kept the stats of their older level** until the next login: the login sent them as they were at the last settlement, and the game takes the new level without working the stats out again.
- **The main secretary's affinity** (1 point every 300 minutes, up to 90) only came with the next login. It comes while playing too.
- **The ships' morale only recovered at login for the server.** The game raises it every six minutes, so in a long session it showed rested ships while the server counted them at 0, and their battles gave less EXP and took affinity away. The server follows the same clock now.
- **A new Exercise season kept the last one's dates and rivals** for whoever was playing when it started, until logging in again. The page takes the new season at once.
- **The fleets of a boss rush**: making the one of a stage erased the ones of the others at the next login. Each stage keeps its own.
- **The energy of the Private Quarters** comes back at midnight with the game open. The game only refills it by itself on Mondays: the rest of the week it stayed spent until logging in again.
- **The Arcade's free coins of the week**, the prices of the ones bought and the month's tickets start over with the game open, not at the next login.
- **The island's restaurants** get the new day's openings and event at midnight, with the island open.
- **The island's reminders on the main screen**, the delegations and restaurants to collect or to start, are there after logging in. They came back only once the island had been visited.
- **Operation Siren's compass** counts the enemies beaten in the zone after logging in, not the ones of every zone.
- **The missions on the level and stars of a ship an event lends** started at 0 the day she came, and only counted her as she is from the next login on.
- **Exercises stored EXP on ships at their level cap**, which the game doesn't show until the next login. They give none past it, as in the official game: only sorties do.
- **A ship that fought at morale 0 only lost affinity when the battle was won.** A defeat takes it too, as in the official game.
- **The campaign and the events gave twice the EXP they should**, to the ships and to the commander. The official recording these rates came from was made during the Double XP event for commanders under level 80 (8 September to 31 October 2026), and the double was taken for the campaign's own. A new commander with that event on got it twice, four times the EXP. Every campaign battle gives now what the English, Chinese and Japanese wikis list for its stage (96 to a ship in 1-1 with an S; 59 to the commander with six ships), and the event doubles it once, event bosses included, also with two such events open.
- **The commander's EXP** drops its fraction instead of rounding, is cut to a half and a tenth of what the rank gives when the commander is more than 20 and 40 levels above the enemy (an A or a B were cut less than they should), and a won Daily Raid gives 60 with an S whatever the fleet's size.
- **A request with nothing in it cut the connection.** The game sends some with an empty list, such as disassembling gear with none chosen: the server couldn't read it, and the game reconnected, asked again every six seconds and stayed loading. Every request made of lists alone is read when it comes empty, and answered.
- **The guaranteed ship of a limited construction that ended** can be claimed for the week that follows, as in the official game: with the builds reached and the ship not taken, the home screen offers it. The server told the game there were no builds, and refused the claim.
- **The Sirens of the Abyssal Zones show their weakness.** The first battle one outlives discovers it, 30 % more damage from shelling, torpedoes or airstrikes, and the next ones may raise it to 50 and 100 %, with the windows and the line of its page the game has for it. It never showed, and they were harder than in the official game. The elite Sirens of the big Obscured Zones have one too, most of the time.
- **The commander's EXP in Operation Siren** follows its own rules: a common fleet gives 0.8 of what a campaign battle gives, a humanoid Siren all of it and a reinforcement nothing, and it is cut at 30 and 60 levels over the enemy, not at 20 and 40. The enemy's level is the one the map shows, the zone's: the server took nearly all of them for level 115, which also let any battle there count for "Defeat a Lv. 100+ fleet".
- **The missions of a guild operation speed up from their start.** Sending more fleets only sped up what was left; in the official game the bonus counts for all the time the mission has been running, so a mission well under way can end the moment the fleets are enough.
- **The ships a guild mission recommends count.** The types it asks for add to its efficiency, enough ships of the class of an elite one double their fleet's, and the ones of its nationalities add to its rating, as the game says before sending them. They changed nothing.

## Upgrading

Replace the binary; the database needs no migration.
