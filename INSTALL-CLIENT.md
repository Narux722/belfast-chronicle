# Installing the server and the game client

This branch works with a **client pack**, kept in its own repository, [belfast-client-pack](https://github.com/Narux722/belfast-client-pack): the bundles the server's local CDN gives the game (patched scripts and tables, event screens recovered from older official asset lists, the art of each rotation) and the local CDN's configuration, with paths relative to it. With the pack, the official EN client installed from its APK turns into the client this branch is made for by itself, the first time it is opened: nothing is copied into the device by hand and no tool other than the server is needed.

This guide takes a Windows PC with nothing installed to the game's main screen. It was followed step by step on a new Android instance with only the published pieces (see [How it was tested](#how-it-was-tested)). [INSTALL.md](INSTALL.md) covers the server's own options in more depth.

## What you need

| What | Version | Needed for | Where it comes from |
|---|---|---|---|
| Windows 10 or 11, 64-bit | | everything | |
| Free disk space | about 65 GB | the game's files twice (about 31 GB in the emulator, 29 GB in the local CDN's mirror), the APK and the pack | |
| Memory | 8 GB or more | the emulator instance takes 4 GB | |
| Internet connection | | the game's sign-in screen (the publisher's SDK) and the game's own files (the official asset CDN) | |
| This repository, `single-player` branch | a release tag (`vYYYY.MM.N`) or the branch | the server | GitHub |
| `belfast.exe` | the same release | running the server | the release's files, or built from source (step 1) |
| The client pack | the same tag as the server | the modified client | [belfast-client-pack](https://github.com/Narux722/belfast-client-pack) |
| MuMu Player (Global) | tested 6.8.15, Android 15 instance | running the game | the emulator's site |
| The game's APK and OBB | 9.4.3 | the game | the Play Store or the emulator's app store (step 5) |
| Git | any | cloning the two repositories | git-scm.com |
| Go | 1.27.2 or newer (`go.mod`) | only to build `belfast.exe` | go.dev |
| Node.js and npm | tested with Node 26 | only to build the back-office page into the binary | nodejs.org |

**SQLite is not installed separately**: the server embeds it (`modernc.org/sqlite`, pure Go) and creates its database by itself. A C compiler is not needed either. To look into the database, any SQLite viewer opens `.cache/belfast.db` with the server stopped.

`curl.exe` and `tar.exe`, used at step 5, come with Windows 10 and 11.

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
| `bundles/` | the patched and added bundles: 1,169 files, 427 MB |
| `rotations/` | the bundles and table rows of each rotation: 17 folders, 36 MB |
| `mirror/` | the hash lists of the pinned version and the group file of the basic download; it also keeps every file the official CDN serves through the local one (git ignores those) |
| `local_cdn.json` | the local CDN's configuration |
| `PACK.json`, `SHA256SUMS` | what was built, and each file's sum |

`local_cdn.json` works as it comes. What each key does, for when something has to change:

| Key | Value in the pack | What it does |
|---|---|---|
| `enabled` | `true` | the server tells the game to download from the local CDN |
| `listen` | `127.0.0.1:8090` | where the local CDN listens (on this PC only) |
| `public_url` | `http://10.0.2.2:8090` | the address the game downloads from: the PC as the emulator sees it, and the same port as `listen` |
| `upstream` | `""` | the official asset CDN of the region, for the game's own files |
| `overrides` | 1,169 bundles | the files served instead of the official ones (`bundles/…`) |
| `added` | 1,165 names | bundles the official lists don't have, added to the game's main list |
| `server_tables` | `servidor/tablas` | the name of the file with the server's changes to the game's tables, made by the server when it starts; keep it as it is (the client reads that name) |
| `rotations` | `rotations` | each rotation's own bundles and rows; the running one is served |
| `mirror` | `mirror` | where the official CDN's lists and files are kept and served from again |
| `client_files` | `client-files/assets` | optional, empty until you fill it: the game's OBB unpacked (below), or the `files` folder of a client that has everything downloaded; served by md5 instead of asking the official CDN |
| `built_for` | the rotation the pack was built with | informative |

**The back-office's pictures** (optional, 1.9 GB). Most of the game's icons come only inside its OBB, which the official CDN doesn't serve, so the back-office shows no picture for them until the local CDN has them. With the OBB of step 5 at hand (`adb pull` copies it from the emulator), unpack it into the pack (`tar` comes with Windows; it takes less than a minute) and start the server again:

```
mkdir client-pack\client-files
tar -xf main.94003.com.YoStarEN.AzurLane.obb -C client-pack\client-files assets/AssetBundles assets/hashes.csv
```

The game itself doesn't need this.

To use other ports or another emulator address, change `listen` and `public_url` together, and `--server-host` (step 3). Edit a copy in `data/EN/server/local_cdn.json` (paths relative to that file) or point `BELFAST_LOCAL_CDN` at it, so the pack stays as cloned.

The version pin (`data/EN/server/version_pin.json`, `"pin": true`) is what keeps the game on 9.4.82: the server answers the game's version check itself and never asks the official one. Leave it pinned (`belfast version` shows it).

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
  LocalCDN/Load | overrides: 1177 bundles (1165 added to the main list)
  LocalCDN/Rotation | rotation r06: 8 bundle(s) and 15 table row(s) of its own
  LocalCDN/Run | on: http://127.0.0.1:8090 (client: http://10.0.2.2:8090) -> https://blhxusstatic.yo-star.com
  Server/Run | listening on 127.0.0.1:80
  LocalCDN/Tables | server tables servidor/tablas: 1508328 bytes, md5 …
  ```

  The log also goes to `logs\belfast-<date>.log`.
- To stop it: close the game first, then Ctrl-C in the console (`Server/Stop … database closed, in one file`). A `.bat` then asks `Terminate batch job (Y/N)?`: answer Y.

### Choosing the rotation

The server opens past events in rotations: 17 of them, each a period of the EN calendar (`h01` to `h04` from 2018 to 2022, `r01` to `r13` from July 2022), with that period's events, banners, shops, packs and cruise pass. The data comes with `r06` running.

**Start with `r05`** (December 2023 to May 2024: Light-Chasing Sea of Stars, Snowrealm Peregrination, Heart-Linking Harmony). It is the rotation played through from start to end in the game; the others pass the server's checks and their screens were walked through, but nobody played them to the end yet.

With the server stopped:

```
bin\belfast.exe events list
bin\belfast.exe events use r05
```

`list` shows each rotation's period and events (`*` marks the running one); `use` switches and the next start serves that rotation's art and table rows. `events check r05` reports, piece by piece, what of a rotation the client can show. Progress in each rotation is kept apart: switching back returns to where it was. `events official` goes back to the official calendar of the client's version.

Switching rotations later works the same way; the game then downloads a few megabytes the next time it is opened.

## 4. The emulator

Install MuMu Player. Its tools are in `C:\Program Files\Netease\MuMuPlayer\nx_main`: `MuMuManager.exe` (instances and their settings) and `adb.exe`. The game needs an instance with **root** and a **writable system disk** (the gateway redirection writes to Android's `hosts`). From a console in that folder, with the instance stopped (the first one is number 0):

```
MuMuManager.exe setting -v 0 -k root_permission -val true -k system_disk_readonly -val false
MuMuManager.exe control -v 0 launch
MuMuManager.exe info -v 0
```

`create -v <n>` makes another instance. `info` shows the instance's adb port (`adb_port`): 16384 for instance 0, 32 more for each next one. The commands below use `adb` for `C:\Program Files\Netease\MuMuPlayer\nx_main\adb.exe` and the device `127.0.0.1:16384`.

If an instance stays starting forever, switch its renderer to DirectX: `MuMuManager.exe setting -v 0 -k renderer_mode -val dx`.

## 5. The game, without opening it

Install the game 9.4.3 (version code 94003) from the Play Store or the emulator's own app store, and don't open it: the store downloads its OBB with it. The server's data is the EN client's 9.4.82, whose assets need this APK; an older APK (9.3.x) can't run them, and a newer one may not either.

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

**Do not open the game yet.** Until the next step it reaches the official servers and updates itself to their current version, which the server's data doesn't match. If it happened, do the next step and then clear the game's data: `adb -s 127.0.0.1:16384 shell pm clear com.YoStarEN.AzurLane`. The APK and the OBB stay, and the game starts over from them.

## 6. The gateway

```
bin\belfast.exe hosts redirect --adb "C:\Program Files\Netease\MuMuPlayer\nx_main\adb.exe" --device 127.0.0.1:16384
bin\belfast.exe doctor --adb "C:\Program Files\Netease\MuMuPlayer\nx_main\adb.exe" --device 127.0.0.1:16384
```

`redirect` points the game's gateway (`blhxusgate.yo-star.com`) and its fallback (`blhxusproxy.yo-star.com`) at `10.0.2.2` in the device's `/system/etc/hosts`, after keeping a copy of the file in `.cache\hosts-backups`. Both are needed: with the first one only, the game falls back to the official server whenever this one is stopped. `hosts status` shows where they point and `hosts release` removes the lines.

`doctor` checks the data, the database, the pin, the port, the two gateways and the installed game, and ends with `Everything in place` (before the first start it notes that the game's asset version can't be read yet).

## 7. First start: download everything

With the server running, open the game. It asks the server for its version and gets 9.4.82; its asset lists come from the pack.

In **Download Game Assets**, keep **Select Downloaded Assets** and confirm; choose **Download all assets**, keep every extra ticked (voices, Live2D, gallery, comics, Private Quarters, island) and confirm: about 30 GB (29.2 GB with the previous version of the game).

Download everything now. The game's own files come from the official CDN, through the local one, by the md5 the pinned version lists, so they are exactly the pinned version's. Whatever is not downloaded now has to come from there later, and the official CDN will not serve this version forever. The local CDN keeps a copy of everything it relays in `client-pack/mirror`, so after one full download that folder holds the whole version, and another installation fed from it needs nothing from the official CDN.

**Download basic assets** (1.6 GB with the previous version) also gives a working client, with the pack's bundles and the server's table changes in it; the rest then comes while playing.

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
| The patched and added bundles, each rotation's art | the client pack repository |
| The server's changes to the game's tables | made by the server when it starts, served as `servidor/tablas` |
| The game's own files of version 9.4.82 | the OBB, then the official CDN by md5, kept in `client-pack/mirror` |
| The game | the APK and the OBB |

## Troubleshooting

- **The game updates itself or reaches the official servers.** Both gateways must point at the server (`belfast hosts status`) and the version must be pinned (`belfast version`). Always close the game before stopping the server.
- **The game stays on LOADING after a download.** Close it and open it again.
- **Events or shops don't match the server.** The game didn't read the server's table changes. The client writes a line about them to the device's log when it starts: `adb -s 127.0.0.1:16384 logcat -d | findstr servidor` shows the number of rows it read (several thousand), or that the file was missing.
- **The local CDN doesn't start.** The log says which configuration it read (`LocalCDN/Load`); without `client-pack/local_cdn.json` and without a file of the installation's own it stays off, and the game downloads the official client.
- **The login panel doesn't show.** `server_config.txt` must be in the game's own data folder, made after the game ran once.
- **Port 80 is taken.** Free it; the game's gateway port can't change.
- **A request is refused.** The server's log names it (`request=… reply=… result=…`). A few refusals are known and harmless (`61005`, `11701`).

## How it was tested

With the client of that time (9.3.23, assets 9.3.397). The move to 9.4.82 was tested on an instance that already had the game: the store updated it to 9.4.3, and the first start downloaded 23.9 GB of 9.4.82 assets through the local CDN before the sign-in. On 2026-12-09, on a new MuMu Player 6.8.15 instance (Android 15) of a PC that also runs another installation, with only: this branch cloned, a binary built from it, the client pack, and the APK and OBB above. Measured:

- The XAPK download took 2 min 52 s; its OBB is the one above byte for byte, and its APK has the same 1,454 entries and signing certificate as the Play Store's.
- Installing the APK took 5 s and copying the OBB 44 s.
- The first start got 9.3.397 from the server and its lists from the pack, without asking the official servers anything.
- With the basic download, 689 MB of the game's own files came from the official CDN. The full download is 29.2 GB in 60,915 files; the official CDN served 59,758 files, 28.8 GB, all of them kept in the local CDN's mirror.
- Without the notification permission answered, the first start after a download stayed on LOADING twice out of twice, and went on after the game was reopened; with it answered at step 5, the first start went straight to the sign-in.
- The game's own login panel, in English, registered a username and made a new commander (its first battle started); then, with a copy of an existing database and `account link`, it reached the main screen of a level 121 commander with the running rotation's art, and its event list with every entry of the rotation.
- The test ran beside another installation, so its server used other ports (18380, 18381 and 18390) and the instance sent port 80 to 18380. An installation of its own uses the ports above and needs none of that.
