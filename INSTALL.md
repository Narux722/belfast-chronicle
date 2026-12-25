# Installing and running Belfast

This guide takes a clean folder to a server the game can log into. It covers the EN region, which is the one this fork is tested with. Everything here runs on your own machine: the server listens on the loopback address unless you tell it otherwise.

## Which installation is yours

| | With the official client | The single-player setup |
|---|---|---|
| What you play | the game as the official server runs it | the events of every year in rotations, bots for company |
| The game | as the store gives it: nothing in it is modified | the same, plus a client pack the server gives it |
| Branch | [`core`](https://github.com/Narux722/belfast-chronicle/tree/core), tags `core-vYYYY.MM.N` | [`single-player`](https://github.com/Narux722/belfast-chronicle/tree/single-player), tags `vYYYY.MM.N` |
| Guide | the next section | [INSTALL-CLIENT.md](https://github.com/Narux722/belfast-chronicle/blob/single-player/INSTALL-CLIENT.md), in that branch |

The rest of this file is the server's own options, the same for both.

## With the official client, step by step

**First, the version.** The `core` branch is made for the EN client **9.4.88** (game 9.4.3, version code 94003). It was the official game's latest on 2026-12-25, and it won't always be: the official one moves on, and `core` has to be raised to it. You don't lose anything that worked, because the server itself tells the game to stay on 9.4.88; what later versions added (ships, events, screens) is not there. `belfast version official` shows the official version of today. Two things follow from it:

- The game has to be one that can run 9.4.88. With the 9.4.3 APK it does; an older one can't, and a newer one was not tried.
- **Don't open the game until step 5.** Before that it reaches the official servers and updates itself past 9.4.88.

The commands are for Windows and the MuMu Player emulator (instance 0); any Android device where you can edit `hosts` works.

1. **The server.** Clone the branch and put the binary of the latest `core-v…` [release](https://github.com/Narux722/belfast-chronicle/releases) in `bin\` (or [build it](#getting-a-binary)):

   ```
   git clone --branch core https://github.com/Narux722/belfast-chronicle belfast
   cd belfast
   ```

2. **Start it**, from that folder:

   ```
   bin\belfast.exe --region EN --listen 127.0.0.1:80 --server-host 10.0.2.2 --admin 127.0.0.1:8081
   ```

   `10.0.2.2` is your PC as an Android emulator sees it. The log ends in `listening on 127.0.0.1:80`. Leave it running and use another console for what follows.

3. **The emulator and the game.** The instance needs root and a writable system disk (both are settings of MuMu Player, with the instance stopped). Install Azur Lane 9.4.3 from the store, with its OBB, and don't open it. If you have the APK and the OBB as files, `adb install` and `adb push` do the same; [INSTALL-CLIENT.md](https://github.com/Narux722/belfast-chronicle/blob/single-player/INSTALL-CLIENT.md#5-the-game-without-opening-it) has the commands and the sums of both files. That guide's steps 4 and 5 are the same here; its client pack is not used.

4. **Send the game to your server**, and check everything:

   ```
   bin\belfast.exe hosts redirect --adb "C:\Program Files\Netease\MuMuPlayer\nx_main\adb.exe" --device 127.0.0.1:16384
   bin\belfast.exe doctor --adb "C:\Program Files\Netease\MuMuPlayer\nx_main\adb.exe" --device 127.0.0.1:16384
   ```

   If the game had been opened before, clear its data so that it starts over on 9.4.88: `adb -s 127.0.0.1:16384 shell pm clear com.YoStarEN.AzurLane`.

5. **Open the game.** It gets 9.4.88 from the server and downloads its files from the official CDN. Choose **Download all assets**: what isn't downloaded now has to come from there later, and the official CDN will not keep this version forever. Then accept the publisher's agreement and sign in: the server makes a new commander for you.

6. **To stop**, close the game first and the server after (Ctrl-C). With the server stopped, a redirected game just can't connect; it doesn't reach the official one.

**Going back to the official servers**: `belfast hosts release`, and the game updates itself the next time it opens. Your commander stays in `.cache/belfast.db`; to come back, `hosts redirect` and clear the game's data.

**When `core` is raised to a newer client**: see [Updating](#updating).

## What you need

- **The server**: this repository, for its `data` folder, and a binary of the same version: the release's (Windows and Linux), or one built with Go 1.27.
- **A game client of the version the data matches.** The data in `data/EN` is the EN client's of version 9.4.88 (APK 9.4.3). A client on another version reads other tables than the server and things break in ways that are hard to tell apart from server bugs. The version pin (below) keeps the client from updating itself.
- **A device you can point at the server**: an Android emulator or phone where you can edit the `hosts` file (root), or one on a network whose DNS you control.

## Getting a binary

Each release has `belfast.exe` (Windows) and `belfast-linux-amd64` (Linux, `chmod +x belfast-linux-amd64` first), with `SHA256SUMS.txt` to check them. The releases of `core` are tagged `core-vYYYY.MM.N` and the ones of `single-player`, `vYYYY.MM.N`: use the one whose tag matches your `data` folder. The commands below say `belfast`: use the name of your binary.

From source:

```
go build -trimpath -ldflags "-s -w" -o bin/belfast ./cmd/belfast
```

The back-office (a web page) is embedded in the binary. To build it yourself, run `npm ci` and `npm run build` in `admin/` before `go build`.

In the `single-player` branch, `go build -tags core ./cmd/belfast` builds the engine alone, without the layer. To play with the official client, the `core` branch is simpler: its data is the official one too.

## Starting the server

Run it from the folder that holds `data` (or set `BELFAST_DATA` to that folder):

```
belfast --region EN --listen 127.0.0.1:80 --server-host <address the device reaches this machine at> --admin 127.0.0.1:8081
```

- `--listen` is where the gateway and the game server listen: one port for both.
- `--server-host` (and `--server-port`, 80 by default) is what the client is told to connect to after the gateway. It must be an address the *device* can reach. On most Android emulators the host machine's loopback is `10.0.2.2`; `127.0.0.1` there is the emulator itself.
- `--admin` is the back-office. It has no password unless you give one (`--admin-password`, or `BELFAST_ADMIN_PASSWORD`): keep it on the loopback address, and set a password if anything else can reach it.
- `--db` is the SQLite database, `.cache/belfast.db` by default. It is created on the first start and migrated on later ones.

The log goes to the console. A line ending in `listening on …` means the server is up. Stop it with Ctrl-C: it stops taking connections, waits for the requests in progress, tells the clients and closes the database in a single file. On Windows the console's mouse selection is off while the server runs: a click on the window would freeze the program until a key was pressed.

## Ports and addresses

| What | Default | Flag |
|---|---|---|
| Gateway and game server (one port) | `127.0.0.1:80` | `--listen`; `--server-host` and `--server-port` (80) are what the client is told to connect to |
| Back-office (web page and its API) | `127.0.0.1:8081` | `--admin` (empty turns it off) |
| Database | `.cache/belfast.db` | `--db` |
| Data folder | `./data` | `BELFAST_DATA` |

Keep everything on the loopback address unless another machine has to reach it. The back-office has no password unless you give one.

## Pointing the game at the server

The EN client asks two hosts for its server: `blhxusgate.yo-star.com` and, when that one fails, `blhxusproxy.yo-star.com`. Both must resolve to your server on the device. In the device's `hosts` file (`/system/etc/hosts` on Android):

```
10.0.2.2   blhxusgate.yo-star.com
10.0.2.2   blhxusproxy.yo-star.com
```

Use the address the device reaches the server at. Redirect **both**: with only the first one, the client falls back to the official gateway whenever your server is stopped, logs into the official server and updates itself.

On an Android emulator with root, `belfast hosts` does it through adb:

```
belfast hosts [status]    where the device sends the region's gateways (reads only)
belfast hosts redirect    send the gateway and its fallback to --target
belfast hosts release     remove those lines: the game reaches the official servers again
    [--adb <path to adb>] [--device <serial>] [--target 10.0.2.2] [--backups <folder>]
```

`redirect` and `release` keep a copy of the device's `hosts` file (in `.cache/hosts-backups` by default) before changing it, and need adb running as root and a writable system partition (most emulators have both as settings). `10.0.2.2` is the host machine's loopback as an Android emulator sees it.

Always close the game before you stop the server, for the same reason.

## Keeping the client on its version

```
belfast version            show whether the version is pinned
belfast version pin        store the official gateway's current version and pin it
belfast version unpin      relay the version check to the official gateway again
belfast version official   show the official gateway's current version, storing nothing
```

While pinned, the server answers the client's version check itself, so the client stops downloading updates and stays on the version the data matches. The data comes pinned to its own version (`data/EN/server/version_pin.json`).

## Checking the setup

```
belfast doctor [--adb <path to adb>] [--device <serial>] [--listen <address>]
```

`doctor` changes nothing. It looks at the data, the database, the version pin and the port, and, with `adb`, at the device: that both gateways point at the server in its `hosts`, that the game is installed and that its resources are of the pinned version. It exits with 1 when something needs fixing.

## Converting a client table

```
belfast lua-table <file.lua> <table> [--out <file.json>]
```

Reads one of the client's configuration tables as a client dump has it (rows written `pg.base.<table>[<id>] = {...}`, as in AzurLaneTools/AzurLaneLuaScripts) and writes it in the JSON shape the server's data uses, to add a table the data lacks or to compare a row with the client's.

## Backups

```
belfast backup --to <folder> [--only-db]
```

This copies the database as it is at one moment into a single file, checked before the command ends, with the server running or not. Without `--only-db` it also copies the server's configuration (`data/<region>/server`) and the binary.

## Logging in without the publisher's SDK

The client has a login panel of its own (a username and a password, checked by the server). It uses it instead of the publisher's SDK when the file `server_config.txt` exists in the game's data folder on the device (`/sdcard/Android/data/com.YoStarEN.AzurLane/files/`); an empty file is enough. The panel is in Chinese in the EN client (the client pack of the single-player branch translates it).

```
belfast account list
belfast account link <username> --commander <id>
belfast account unlink <username>
```

`link` makes a username log into a commander that already exists, whatever account it was created with, so a commander made through the SDK can be reached with the game's own panel. The password is the first line of standard input; only its hash is stored. A commander has one username: linking another replaces it.

## Real-money purchases

The server refuses every real-money purchase. Do not change that: the client reacts to an accepted purchase by calling the store's billing.

## The single-player layer

The `single-player` branch is this server plus a layer for someone playing alone. Each feature has a file under `data/EN/server` with an `"enabled"` switch, read when the server starts; the log says what is on. A file with a syntax error or a key the server doesn't know leaves that feature off, with a line in the log.

That folder is the `vanilla` profile: the official balance with the event rotations, a shop with nothing to pay, bots for the Exercises, the guild and META Showdown, and battle speeds up to x4. What changes the balance or the pace (all the days of an event at once, faster timers, more generous rates, a bigger dorm…) comes off. A profile in `data/EN/server/profiles/<name>`, chosen in `data/EN/server/profile.json` (`{"profile": "<name>"}`), replaces the folder's files with its own: the branch ships `custom`, every gain, cost and wait multiplier at 1. `belfast profile list|show|use <name>` lists, shows and switches it, with the server stopped and the database backed up first; a database is played with one profile.

The layer changes values the game also reads from its own tables (dates of events and shops, prices, limits), and an unmodified game shows or hides things by its own copy. That is why the branch goes with a client pack, which its `INSTALL-CLIENT.md` installs. **With the unmodified client, use `core`.**

## Troubleshooting

- **The game downloads an update or logs into the official server.** Both gateways must point at your server (see above) and the version must be pinned. Close the game before stopping the server.
- **The game can't connect after the title screen.** `--server-host` must be an address the device reaches: `127.0.0.1` on an emulator is the emulator itself.
- **A feature doesn't do anything.** Read the start-up log: every optional feature says whether it is on, and a configuration file with a mistake says so and leaves only that feature off.
- **A request is refused.** The log names the request and why (`request=… reply=… result=…`, and a line from the system involved).
- **Something broke after an update.** Restore the backup made before it (`belfast backup --to <folder>`) and the previous binary.

## Updating

- **The server**, with the game closed:
  1. Stop it and make a backup (`belfast backup --to <folder>`). Keep `.cache`: it has the database.
  2. Replace the binary and the **whole** `data` folder. Don't keep the old `data/EN/server`: most of what is in it comes with each version, and a server started with an older one lacks what the new version brings (the log names the files that are missing).
  3. Put back in `data/EN/server` only the files you made or changed yourself.
  4. Start it: the database migrates itself.
- **The game**: a newer client needs the data of its version. Until the data is updated, keep the version pinned.

## License

GNU General Public License v3.0, as upstream ([catgirl-systems/belfast](https://github.com/catgirl-systems/belfast)). See [LICENSE](LICENSE).
