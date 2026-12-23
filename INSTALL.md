# Installing and running Belfast

This guide takes a clean folder to a server a game client can log into. It covers the EN region, which is the one this fork is tested with. Everything here runs on your own machine: the server listens on the loopback address unless you tell it otherwise.

## Quick start

1. Get `data/` and a binary: clone this repository and take the binary of its release, or build it (see [Getting a binary](#getting-a-binary)).
2. Start the server from the folder that holds `data`: `belfast --region EN --listen 127.0.0.1:80 --server-host 10.0.2.2 --admin 127.0.0.1:8081` (`10.0.2.2` is the host as most Android emulators see it).
3. On the device, point `blhxusgate.yo-star.com` and `blhxusproxy.yo-star.com` at that address in its `hosts` file.
4. Run `belfast doctor` (with `--adb` for an emulator) and fix what it reports.
5. Open the game and log in. Close the game before you stop the server.

The sections below explain each step.

## What you need

- **The server**: this repository, for its `data` folder, and a binary of the same version: the release's (Windows and Linux), or one built with Go 1.27.
- **A game client of the version the data matches.** The data in `data/EN` is the EN client's of version 9.4.85 (APK 9.4.3). A client on another version reads other tables than the server and things break in ways that are hard to tell apart from server bugs. `belfast version` (below) keeps the client from updating itself.
- **A device you can point at the server**: an Android emulator or phone where you can edit the `hosts` file (root), or one on a network whose DNS you control.

## Getting a binary

Each release has `belfast.exe` (Windows) and `belfast-linux-amd64` (Linux, `chmod +x belfast-linux-amd64` first), with `SHA256SUMS.txt` to check them. Use the one whose tag matches your `data` folder. The commands below say `belfast`: use the name of your binary.

From source:

```
go build -trimpath -ldflags "-s -w" -o bin/belfast ./cmd/belfast
```

The back-office (a web page) is embedded in the binary. To build it yourself, run `npm ci` and `npm run build` in `admin/` before `go build`.

`go build -tags core ./cmd/belfast` builds the engine alone: the official behavior, without the single-player conveniences of this fork.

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

The branch with the single-player layer adds conveniences for someone playing alone (faster timers, more generous rates, bots for the exercises, the guild and META Showdown, past events in rotations…). Each one has a file under `data/EN/server` with an `"enabled"` switch, read when the server starts; the log says what is on. A file with a syntax error or a key the server doesn't know leaves that feature off, with a line in the log.

That folder is the `vanilla` profile: the official balance with the event rotations and a shop with nothing to pay, the other conveniences off. A profile in `data/EN/server/profiles/<name>`, chosen in `data/EN/server/profile.json` (`{"profile": "<name>"}`), replaces the folder's files with its own: the branch ships `custom`, every gain, cost and wait multiplier at 1. `belfast profile list|show|use <name>` lists, shows and switches it, with the server stopped and the database backed up first; a database is played with one profile.

Some of them change values the game also reads from its own tables (dates of events and shops, prices, limits). The game does not see those changes: it shows or hides things by its own copy. They only work as intended with a client that reads the server's values: the single-player branch provides one, a client pack its `INSTALL-CLIENT.md` installs. With the unmodified client, go back to the official calendar (`belfast events official`) and leave the shop by rotation off (`shop_scheme.json`).

## Troubleshooting

- **The game downloads an update or logs into the official server.** Both gateways must point at your server (see above) and the version must be pinned. Close the game before stopping the server.
- **The game can't connect after the title screen.** `--server-host` must be an address the device reaches: `127.0.0.1` on an emulator is the emulator itself.
- **A feature doesn't do anything.** Read the start-up log: every optional feature says whether it is on, and a configuration file with a mistake says so and leaves only that feature off.
- **A request is refused.** The log names the request and why (`request=… reply=… result=…`, and a line from the system involved).
- **Something broke after an update.** Restore the backup made before it (`belfast backup`) and the previous binary.

## Updating

- **The server**, with the game closed:
  1. Stop it and make a backup (`belfast backup`). Keep `.cache`: it has the database.
  2. Replace the binary and the **whole** `data` folder. Don't keep the old `data/EN/server`: most of what is in it comes with each version, and a server started with an older one lacks what the new version brings (the log names the files that are missing).
  3. Put back in `data/EN/server` only the files you made or changed yourself.
  4. Start it: the database migrates itself.
- **The game**: a newer client needs the data of its version. Until the data is updated, keep the version pinned.

## License

GNU General Public License v3.0, as upstream ([catgirl-systems/belfast](https://github.com/catgirl-systems/belfast)). See [LICENSE](LICENSE).
