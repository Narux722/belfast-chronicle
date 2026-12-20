# Unreleased

On `dev`, not released yet · engine: [unreleased](../engine/unreleased.md) · EN client 9.4.85 (game 9.4.3) · previous: [v2026.12.8](v2026.12.8.md)

This file becomes the next version's when it is released.

## Engine

The fixes of [the engine's unreleased list](../engine/unreleased.md): the ships a stage has dropped, which went back to unknown when another was cleared, the guild shop after joining a guild, the reward of Le Fantasque's four hidden paws, the Operation Siren devices shown on top of an island, a console window that could freeze the whole server, the UR vouchers of the event minigames, the guild's funds log in order, and one read of the dock instead of three after a request with task events.

## Single-player layer

- The buttons of an event's page in a rotation lead to that event: `local_event` now also names its limited construction, so Build opens its own banner instead of the rotation's first one, and the skins an event page offers get the rotation's window, so its Shop button knows the sale is open. The Black Friday page counts down to the end of the rotation.
- The minigame rounds of a rotation give the UR vouchers its open shop takes. Where a rotation mixes the two runs of an event, they gave those of the other run (`r05`, `r08`) or none (`r06`, `r09`).
- Light-Chasing Sea of Stars (`r05`) gets back its five challenge missions and its random daily mission, 50 vouchers and five more a day, which sat in `r11`.
- The game no longer says "Invalid Input" at login with the last rotation: it asked for the Juustagram posts of the newest event, whose text only the official server has. They wait until the server knows them.

### Static bots

A server for one player now has company: 450 made-up commanders in `bot_census.json`, each with a name, a level and a set of fleets taken from 284 whose strength was measured in the game's own combat. They are fixed: nothing in them grows or learns. Each of the four files below turns its part on; all of them are off in the base folder.

- Exercises (`exercise_bots.json`, `census`): the 450 are rivals in a season of their own. They win and lose exercises against each other, move in the ranking, show another of their fleets at every refill of the attempts, and end the season as high as their fleets allow: the strongest are always at the top, and all 14 ranks have somebody. Nothing of it is stored; the server works the season out from the clock, the same every time. They replace the nine bots of before; rivals written in the file still work.
- Exercises left unplayed count (`unused_attempts`): a win is also worth up to two of the attempts that ran out since the season began, so a few exercises a day keep the place a fleet deserves. `0` is the official count.
- Guild (`guild_bots.json`, `census`): the bot members have names, levels and portraits of their own. Each lends two ships for the guild's boss, as any member does, and an administrator can recommend them.
- Guilds of bots (`bot_guilds.json`, new): twelve guilds on the join page and in its search, with 17 to 45 members. An application to one is never answered.
- META Showdown (`world_boss.json`, `census` and `guild_count`): the bosses of other commanders belong to those bots, and some to members of your own guild, under the guild's tab. Asking the guild for support brings members of the guild; asking the world brings the rest.

## Client pack

- The dock, the depot and every other list of icons keep their speed during a long session: for each new icon the game measured again all the ones it already had, so an icon of the dock took over half a second after a while. Now 33 to 50 ms, with the same memory limit.
- Gear transformation opens without freezing for half a second.
- The rewards of several sorties appear all at once, from the top, instead of one every 0.15 seconds.
- The pages, buttons and Events cards of every rotation lead to their own event: 56 links of 18 rotations opened another event's construction, shop or page, or said the event had ended. Two events that share a window (`r08`, `r11`) have a card each.
- A bullet without a speed no longer stops a battle, a rare fault of the game itself.
- Logging in freezes the game for less time. The Commander's Manual walked the whole task table, more than eleven thousand rows and each one loaded on the way, to find its few tasks of one kind: once per fleet at login, and again on every fleet change. It now uses the table's own index, which gives the same list. On the test device the game takes 0.99 s instead of 1.37 s to process the player's data, and holds 13 MB less.
- Coming back from a menu stutters less. At every scene exit the game ran a whole cycle of the Lua collector over some 300 MB of tables; that cycle now waits until 24 MB of new memory piled up, and the collection that frees Unity's memory runs as before. The long frames after closing a menu add up to 167 to 217 ms instead of 283 to 333, and the process uses the same memory.
- The server's tables are read in half the time at start: 195 ms instead of 387 on the test device.
- The depot counts again the gear it gets when it already has some of the same kind: since the previous change to it, the count only went up after logging in again, and scrapping it said there wasn't enough. It was never in a release.
- The EVENT button of the campaign map always leads to the maps of the main event. After a visit to the page of an event without maps it left the player where they were.
- The ship in a Tactical Class comes back by itself when her card doesn't load or stays transparent; the game drew it once and never looked at it again.
- A stage the server sends again keeps the ships the game already knew it drops, so they stay known with `all_stars_on_win` too, when the won stage is sent to show its stars.
- The Guild tab of the shop tells why it is empty: without a guild it has the lock of the other closed shops, and touching it says "You haven't joined a Guild yet". The game showed a blank page. It opens as soon as there is a guild.
- The boss of a guild operation can be fought as soon as the last mission before it ends. The page only asked the server again every half hour, so the boss stayed closed until the game was restarted.
- The answers of the Island's stories show their icon instead of stopping the story, a fault of the mod that speeds the stories up.

## Upgrading

To be written with the release.
