# Installing the server and the game client

This guide installs the **single-player setup**: this branch and the game with its client pack.

> **To play with the official game, unmodified, this is not the guide.** That is the [`core`](https://github.com/Narux722/belfast-chronicle/tree/core) branch, and its [INSTALL.md](https://github.com/Narux722/belfast-chronicle/blob/core/INSTALL.md#with-the-official-client-step-by-step) installs it step by step, without a client pack.

This branch works with a **client pack**, kept in its own repository, [belfast-client-pack](https://github.com/Narux722/belfast-client-pack): the bundles the server's local CDN gives the game (patched scripts and tables, event screens recovered from older official asset lists, the art of each rotation), the game's icons for the back-office, and the local CDN's configuration. With the pack, the official EN game becomes the client this branch is made for the first time it is opened: nothing is copied into the device by hand and no tool other than the server is needed.

It takes a Windows PC with nothing installed to the game's main screen. It was followed step by step on a new Android instance with only the published pieces (see [How it was tested](#how-it-was-tested)). [INSTALL.md](INSTALL.md) covers the server's own options in more depth.

**The version**: everything here is made for the EN client **9.4.88** (game 9.4.3). It was the official game's own on 2026-12-25; that one moves on, and the server keeps yours on 9.4.88, and the pack, the server and the game are raised together, in a release.

## What you need

| What | Version | Needed for | Where it comes from |
|---|---|---|---|
| Windows 10 or 11, 64-bit | | everything | |
| Free disk space | about 70 GB | the game's files twice (some 32 GB in the emulator, 30 GB in the local CDN's mirror), and the pack (1 GB, 2 GB once cloned) | |
| Memory | 8 GB or more | the emulator instance takes 4 GB | |
| Internet connection | | the game's sign-in screen (the publisher's SDK) and the game's own files (the official asset CDN) | |
| This repository, `single-player` branch | a release tag (`vYYYY.MM.N`) or the branch | the server | GitHub |
| `belfast.exe` | the same release | running the server | the release's files, or built from source (step 1) |
| The client pack | the same tag as the server | the modified client | [belfast-client-pack](https://github.com/Narux722/belfast-client-pack) |
| MuMu Player (Global) | tested 6.8.15, Android 15 instance | running the game | the emulator's site |
| The game (its APK and OBB) | 9.4.3 | the game | the Play Store or the emulator's app store (step 5) |
| Git | any | cloning the two repositories | git-scm.com |
| Go | 1.27.5 or newer (`go.mod`) | only to build `belfast.exe` | go.dev |
| Node.js and npm | tested with Node 26 | only to build the back-office page into the binary | nodejs.org |

**SQLite is not installed separately**: the server embeds it (`modernc.org/sqlite`, pure Go) and creates its database by itself. A C compiler is not needed either. To look into the database, any SQLite viewer opens `.cache/belfast.db` with the server stopped.

## 1. The server

```
git clone --branch single-player https://github.com/Narux722/belfast-chronicle belfast
cd belfast
```

`--branch vYYYY.MM.N` instead takes a given release; `single-player` is always the latest one. Put the release's `belfast.exe` in `bin\`, or build it:

```
go build -trimpath -ldflags "-s -w" -o bin/belfast.exe ./cmd/belfast
```

Go downloads the modules the first time. The back-office page (`http://127.0.0.1:8081`) is built into the binary only when `admin/` was built first (`cd admin`, `npm ci`, `npm run build`); without it the binary works the same and the page is empty. A release binary has it.

## 2. The client pack

From the same folder (the one that holds `data`), with the tag of the release you run:

```
git clone --depth 1 --branch vYYYY.MM.N https://github.com/Narux722/belfast-client-pack client-pack
```

(`--branch main` takes the latest pack, which goes with the `single-player` branch.) The server finds `client-pack/local_cdn.json` by itself, as long as the installation has no `data/EN/server/local_cdn.json` of its own. The pack holds:

| Path | What it is |
|---|---|
| `bundles/` | the patched and added bundles: 2,284 files, 764 MB |
| `rotations/` | the bundles and table rows of each rotation: 20 folders, 290 MB |
| `mirror/` | the hash lists of the pinned version, the group file of the basic download and five Juustagram pictures the official CDN doesn't have; it also keeps every file the official CDN serves through the local one (git ignores those) |
| `icons/` | the game's icons as it ships them: 25,630 files, 397 MB. Most come only inside the game's OBB, which the official CDN doesn't serve; they give the back-office its pictures, and stay here if a later version of the game drops one |
| `local_cdn.json` | the local CDN's configuration |
| `PACK.json`, `SHA256SUMS` | what was built, and each file's sum |

`local_cdn.json` works as it comes. What each key does, for when something has to change:

| Key | Value in the pack | What it does |
|---|---|---|
| `enabled` | `true` | the server tells the game to download from the local CDN |
| `listen` | `127.0.0.1:8090` | where the local CDN listens (on this PC only) |
| `public_url` | `http://10.0.2.2:8090` | the address the game downloads from: the PC as the emulator sees it, and the same port as `listen` |
| `upstream` | `""` | the official asset CDN of the region, for the game's own files |
| `overrides` | 2,284 bundles | the files served instead of the official ones (`bundles/…`) |
| `added` | 2,242 names | bundles the official lists don't have, added to the game's main list |
| `server_tables` | `servidor/tablas` | the name of the file with the server's changes to the game's tables, made by the server when it starts; keep it as it is (the client reads that name) |
| `rotations` | `rotations` | each rotation's own bundles and rows; the running one is served |
| `mirror` | `mirror` | where the official CDN's lists and files are kept and served from again |
| `client_files` | `icons` | the back-office's pictures: the pack's icons. Another folder of the same shape also works: the game's OBB unpacked (its `assets` folder), or the `files` folder of a client that has everything downloaded; served by md5 instead of asking the official CDN |
| `built_for` | the rotation the pack was built with | informative |

To use other ports or another emulator address, change `listen` and `public_url` together, and `--server-host` (step 3). Edit a copy in `data/EN/server/local_cdn.json` (paths relative to that file) or point `BELFAST_LOCAL_CDN` at it, so the pack stays as cloned.

The version pin (`data/EN/server/version_pin.json`, `"pin": true`) is what keeps the game on 9.4.88: the server answers the game's version check itself and never asks the official one. Leave it pinned (`belfast version` shows it).

## 3. Starting the server

From the folder that holds `data` (the server reads `data` relative to where it runs), in a console:

```
bin\belfast.exe --region EN --listen 127.0.0.1:80 --server-host 10.0.2.2 --admin 127.0.0.1:8081
```

or with a `start-belfast.bat` beside `data`:

```
@echo off
cd /d "%~dp0"
bin\belfast.exe --region EN --listen 127.0.0.1:80 --server-host 10.0.2.2 --admin 127.0.0.1:8081
pause
```

- Port 80 must be free (`netstat -ano | findstr :80`). The game always asks for its gateway on port 80.
- `--server-host 10.0.2.2` is the PC as an Android emulator sees it; `127.0.0.1` would be the emulator itself.
- Everything listens on `127.0.0.1` only. Windows needs no firewall rule: the emulator reaches the PC through its own network translation.
- The first start creates `.cache/belfast.db`, reads every bundle of the pack once (a few seconds; the sums go to `client-pack/.local_cdn.sums`) and makes the table file. The log ends with lines like:

  ```
  LocalCDN/Mirror | client files client-pack\icons: 25630 bundles in 1 lists
  LocalCDN/Load | overrides: 2296 bundles (2242 added to the main list)
  LocalCDN/Rotation | rotation r19: 12 bundle(s) and 21 table row(s) of its own
  LocalCDN/Run | on: http://127.0.0.1:8090 (client: http://10.0.2.2:8090) -> https://blhxusstatic.yo-star.com
  Server/Run | listening on 127.0.0.1:80
  LocalCDN/Tables | server tables servidor/tablas: … bytes, md5 …
  ```

  The log also goes to `logs\belfast-<date>.log`.
- To stop it: close the game first, then Ctrl-C in the console (`Server/Stop … database closed, in one file`). A `.bat` then asks `Terminate batch job (Y/N)?`: answer Y.

### Choosing the rotation

The server opens past events in rotations: 20 of them, each a period of the EN calendar (`r01` to `r20`, from August 2018 on), with that period's events, banners, shops, packs and cruise pass. The data comes with `r19` running. [The README](README.md#the-rotations) lists what each one holds.

Which one to begin with:

- **`r01`** (August 2018 to April 2019), to go through the history in order.
- **`r11`** (December 2023 to May 2024: Light-Chasing Sea of Stars, Snowrealm Peregrination, Heart-Linking Harmony), **`r19`** (August to December 2026: Depths of the Astrarium, Tales of the Paranormal, Tempesta and the Corridor of Fog) or **`r20`** (December 2026: To You, My Hero), for the ones a person has played. In the others every screen was opened and looked at, but nobody has played them from beginning to end.

With the server stopped:

```
bin\belfast.exe events list
bin\belfast.exe events use r01
```

`list` shows each rotation's period and events (`*` marks the running one); `use` switches and the next start serves that rotation's art and table rows. `events check r01` reports, piece by piece, what of a rotation the client can show. Progress in each rotation is kept apart: switching back returns to where it was. `events official` opens the official calendar of the client's version instead of a rotation.

Switching rotations later works the same way; the game then downloads a few megabytes the next time it is opened.

### Company: the bots

The server fills the Exercises, your guild and META Showdown with made-up commanders, and nothing has to be done for it. In the guild they join the one **you create**, from commander level 11 and for 300 gems, as in the official game; the guilds of the join page are theirs, and only to look at.

Each part is a file in `data/EN/server` with an `"enabled"` switch: `exercise_bots.json` (rivals and their ranking), `guild_bots.json` (the members of your guild), `bot_guilds.json` (the guilds of the join page) and `world_boss.json` (other commanders' META bosses).

### Changing how it plays

As it comes, prizes, costs, timers and rates are the official ones, and an event goes day by day from the moment you choose its rotation. To change that, choose a profile, with the server stopped:

```
bin\belfast.exe profile use custom
```

`custom` plays the same and has one number for each thing that is won, spent or waited, in the files of `data/EN/server/profiles/custom`. The switches that go further (every day of an event open at once, a dorm of ten ships a floor, resources that refill, short waits…) are the files of `data/EN/server` that come with `"enabled": false`: copy the one you want to the profile and turn it on there. The [README](README.md#making-it-yours-profiles) lists them all.

## 4. The emulator

Install MuMu Player. Its tools are in `C:\Program Files\Netease\MuMuPlayer\nx_main`: `MuMuManager.exe` (instances and their settings) and `adb.exe`. The game needs an instance with **root** and a **writable system disk** (the gateway redirection writes to Android's `hosts`). From a console in that folder, with the instance stopped (the first one is number 0):

```
MuMuManager.exe setting -v 0 -k root_permission -val true -k system_disk_readonly -val false
MuMuManager.exe control -v 0 launch
MuMuManager.exe info -v 0
```

`create -v <n>` makes another instance. `info` shows the instance's adb port (`adb_port`): 16384 for instance 0, 32 more for each next one. The commands below use `adb` for `C:\Program Files\Netease\MuMuPlayer\nx_main\adb.exe` and the device `127.0.0.1:16384`.

An instance usually starts in less than a minute. If it stays starting (`info` ends with `VERR_ROM_START_TIMEOUT`), switch its renderer to DirectX and launch it again:

```
MuMuManager.exe control -v 0 shutdown
MuMuManager.exe setting -v 0 -k renderer_mode -val dx
MuMuManager.exe control -v 0 launch
```

If it also stays stopping, end its `MuMuNxDevice.exe` in the Task Manager before launching it.

## 5. The game, without opening it

Install the game 9.4.3 (version code 94003) from the Play Store or the emulator's own app store, and don't open it: the store downloads its OBB with it. The server's data is the EN client's 9.4.88, whose assets need this APK; an older APK can't run them, and a newer one may not either.

Check them: the OBB must be exactly this one (`/sdcard/Android/obb/com.YoStarEN.AzurLane/`), and the APK this one (`adb shell pm path com.YoStarEN.AzurLane` gives its path; `adb pull` copies it out):

| File | Bytes | md5 |
|---|---|---|
| `main.94003.com.YoStarEN.AzurLane.obb` | 1,895,523,709 | `b7c22fb47c81955c11ca92de48309cfb` |
| `base.apk` (version 9.4.3, code 94003) | 73,676,447 | `fb70b8ee7b1d59377db9ca4532abc9ee` (MuMu Player's store) |

`certutil -hashfile <file> MD5` gives a file's md5.

If you have the APK and the OBB as files instead, install them:

```
adb connect 127.0.0.1:16384
adb -s 127.0.0.1:16384 install base.apk
adb -s 127.0.0.1:16384 shell mkdir -p /sdcard/Android/obb/com.YoStarEN.AzurLane
adb -s 127.0.0.1:16384 push main.94003.com.YoStarEN.AzurLane.obb /sdcard/Android/obb/com.YoStarEN.AzurLane/
```

Answer the game's notification permission now, so that Android doesn't ask for it in the middle of the first start (the game then stays on LOADING; see step 8). This denies it; `pm grant` instead allows it:

```
adb -s 127.0.0.1:16384 shell pm revoke com.YoStarEN.AzurLane android.permission.POST_NOTIFICATIONS
adb -s 127.0.0.1:16384 shell pm set-permission-flags com.YoStarEN.AzurLane android.permission.POST_NOTIFICATIONS user-set user-fixed
```

**Do not open the game yet.** Until the next step it reaches the official servers and updates itself to their current version, which the server's data doesn't match. If it happened, do the next step and then clear the game's data: `adb -s 127.0.0.1:16384 shell pm clear com.YoStarEN.AzurLane`. The APK and the OBB stay, and the game starts over from them. Clearing the data also forgets the answer about notifications: give the two `pm` commands above again.

## 6. The gateway

```
bin\belfast.exe hosts redirect --adb "C:\Program Files\Netease\MuMuPlayer\nx_main\adb.exe" --device 127.0.0.1:16384
bin\belfast.exe doctor --adb "C:\Program Files\Netease\MuMuPlayer\nx_main\adb.exe" --device 127.0.0.1:16384
```

`redirect` points the game's gateway (`blhxusgate.yo-star.com`) and its fallback (`blhxusproxy.yo-star.com`) at `10.0.2.2` in the device's `/system/etc/hosts`, after keeping a copy of the file in `.cache\hosts-backups`. Both are needed: with the first one only, the game falls back to the official server whenever this one is stopped. `hosts status` shows where they point and `hosts release` removes the lines.

`doctor` checks the data, the database, the pin, the port, the two gateways and the installed game, and ends with `Everything in place` (before the first start it notes that the game's asset version can't be read yet).

## 7. First start: download everything

With the server running, open the game. It asks the server for its version and gets 9.4.88; its asset lists come from the pack.

In **Download Game Assets**, keep **Select Downloaded Assets** and confirm; choose **Download all assets**, keep every extra ticked (voices, Live2D, gallery, comics, Private Quarters, island) and confirm: 30.3 GB in all, 17.8 GB of them without the extras.

Download everything now. The game's own files come from the official CDN, through the local one, by the md5 the pinned version lists, so they are exactly the pinned version's. Whatever is not downloaded now has to come from there later, and the official CDN will not serve this version forever. The local CDN keeps a copy of everything it relays in `client-pack/mirror`, so after one full download that folder holds the whole version, and another installation fed from it needs nothing from the official CDN.

**Download basic assets** (1.7 GB) also gives a working client, with the pack's bundles and the server's table changes in it; the rest then comes while playing. The game remembers the choice: to change it, clear the game's data (the command at the end of step 5, and the notification answer after it).

## 8. The first screens

- If the notification permission was not answered at step 5, the first start after the download stays on **LOADING**: Android's question doesn't show while the game loads. Close the game (`adb -s 127.0.0.1:16384 shell am force-stop com.YoStarEN.AzurLane`, or from Android) and open it again; the question then shows, and it comes back at every start until it is allowed.
- The publisher's **User Agreement** has to be accepted to go on.
- Sign in. The publisher's sign-in (e-mail, Google, Facebook, or the other methods under ⋮) makes a new commander on this server. For a commander that already exists, use the game's own login panel (below).

## Moving a commander to a new installation

1. On the old installation, with the server running or not: `bin\belfast.exe backup --to <folder> --only-db`.
2. On the new one, with the server stopped, put that `belfast.db` in `.cache\` and start the server (it migrates the database if needed).
3. Give the commander a username: `bin\belfast.exe account link <username> --commander <id>`, with the password on the first line of standard input (it can't be empty). `bin\belfast.exe account list` shows it.
4. Once the game has been opened (its data folder has to be the game's own), turn its login panel on: `adb -s 127.0.0.1:16384 shell touch /sdcard/Android/data/com.YoStarEN.AzurLane/files/server_config.txt`. The game reads it when it starts: if it is running, close it and open it again.
5. The title screen then shows the **Account** button and the panel: **Username**, **Password (if any)**, **Log in**, and **Register**, which asks only for a username (an account made that way has no password).

A commander with many ships and skins needs their files before the main screen: if everything was not downloaded at step 7, the game downloads them right after the sign-in (5.7 GB for a level 121 commander).

## What comes from where

| What | Where |
|---|---|
| The server, its data, the version pin | this repository, `single-player` |
| The patched and added bundles, each rotation's art, the game's icons | the client pack repository |
| The server's changes to the game's tables | made by the server when it starts, served as `servidor/tablas` |
| The game, and 38,114 of its version's 98,988 files | the store: the APK and the OBB |
| The rest of the game's own files | the official CDN by md5, through the local one, which keeps them in `client-pack/mirror` |

## Updating

The game, the server and the client pack go together: update the three. What you have played stays in `.cache/belfast.db`, each rotation's progress included.

**Install the new version beside the old one and bring your progress over.** The old folder stays as it was, to go back to. Don't use `git pull` over it: choosing a rotation or a profile writes in files git keeps too, and it stops halfway.

1. Close the game, stop the server and make a backup, from the folder of your server: `bin\belfast.exe backup --to ..\belfast-backup` (a folder that doesn't exist yet). Then rename the whole folder: `cd ..` and `ren belfast belfast-old`.
2. Get the new server and its client pack as in steps [1](#1-the-server) and [2](#2-the-client-pack), with the tag of the release, and put its `belfast.exe` in `bin\`.
3. Bring what you have played: `xcopy /E /I ..\belfast-old\.cache .cache`. Only if you made them, copy also `profile.json`, your folder in `profiles` and your `local_cdn.json`, from the old `data\EN\server` to the new one. Nothing else of the old `data`: a server with older files lacks what the new version brings, and its log names the ones that are missing.
4. Choose your rotation again: `bin\belfast.exe events use <id>`. The new `data` folder comes with its own choice. If you start the server without doing it, nothing is lost: what you played is kept with its rotation and comes back when you choose it.
5. Start the server and then open the game, which downloads what changed.

Keep `belfast-old` until you have played with the new version. To go back, close the game, stop the new server and start the old one.

## Troubleshooting

- **The game updates itself or reaches the official servers.** Both gateways must point at the server (`belfast hosts status`) and the version must be pinned (`belfast version`). Always close the game before stopping the server.
- **You want to go back to the official servers.** Clear the game's data first (`adb -s 127.0.0.1:16384 shell pm clear com.YoStarEN.AzurLane`): it takes the pack's files out of the game. Then `belfast hosts release`. Never take a game with the pack to the official servers.
- **The game stays on LOADING after a download.** Close it and open it again.
- **Events or shops don't match the server.** The game didn't read the server's table changes. The client writes a line about them to the device's log when it starts: `adb -s 127.0.0.1:16384 logcat -d | findstr server-tables` shows how many rows it read (`[server-tables] 6945 rows…` with the shipped data), or that they were not loaded.
- **The local CDN doesn't start.** The log says which configuration it read (`LocalCDN/Load`); without `client-pack/local_cdn.json` and without a file of the installation's own it stays off, and the game downloads the official client.
- **The login panel doesn't show.** `server_config.txt` must be in the game's own data folder, made after the game ran once.
- **Port 80 is taken.** Free it; the game's gateway port can't change.
- **A request is refused.** The server's log names it (`request=… reply=… result=…`). A few refusals are known and harmless (`61005`, `11701`).

## How it was tested

On 2026-12-19, with the game 9.4.3 and its assets 9.4.85, on a new MuMu Player 6.8.15 instance (Android 15) of a PC that also runs another installation, with only what is published: this repository and the client pack cloned at `v2026.12.8`, the release's `belfast.exe`, and the APK and OBB above, installed from files. Measured:

- The instance didn't start with its own renderer: after the change to DirectX (step 4) it was up in 22 seconds.
- Installing the APK took 3 s and copying the OBB 49 s. `belfast doctor` found everything in place before the first start.
- The first start got 9.4.85 from the server and its lists from the pack, without asking the official servers for them. MuMu Player shows an ad over the game the first time: close it with its ×.
- The full download is 30.3 GB, 17.8 GB without the extras. The basic one is 1.7 GB and took a minute and a half; after it the game went straight to its title screen, with the notification permission answered at step 5.
- The game then had the 1,169 bundles the pack added then, the repaired ones of its main list and the server's table changes (`[server-tables] 7040 rows` with the rotation of December 2023). The repaired furniture of Private Quarters isn't in the basic download: it comes with that mode's own files.
- With the publisher's User Agreement accepted, the game's own login panel, in English, registered a username and entered the server. A new commander played the prologue's battle, built a first ship, cleared 1-1 and claimed its first rewards, with the running rotation's art on the main screen and its events open in the Events panel. Neither the server nor the game logged an error.
- It ran beside another installation, so its server used other ports (18380, 18381 and 18390) and the instance sent port 80 to 18380. An installation of its own uses the ports above and needs none of that.

Of the 98,988 files the version's lists name, the OBB brings 38,114 and the client pack replaces 63; the other 60,811 come from the official CDN, which answered for each of the 712 asked of it that day.

On 2026-12-09, with an earlier version of the game (9.3.23, assets 9.3.397):

- The full download left 59,758 files, 28.8 GB, in the local CDN's mirror.
- Without the notification permission answered, the first start after a download stayed on LOADING twice out of twice, and went on after the game was reopened.
- With a copy of an existing database and `account link`, the game reached the main screen of a level 121 commander with the running rotation's art, and its event list with every entry of the rotation.
