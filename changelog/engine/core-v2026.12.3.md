# core-v2026.12.3 — the EN client 9.4.82

Released 2026-12-12 · EN client 9.4.82 (game 9.4.3) · previous: [core-v2026.12.2](core-v2026.12.2.md) · single-player build: v2026.12.3

**The server moves to the EN client 9.4.82** (the game 9.4.3 from the store). A client on 9.3.x no longer matches its data.

## Data

- The tables of 9.4.82, with what 9.3.400 brought on 2026-12-03: Le Terrible META and its skins, new augments, skins and gear, new mission and activity rows.
- The version pin names the new version.

## Protocol

- Operation Siren's port shops buy a whole basket in one request, as the new client asks.
- A gallery picture can be a drop, and it unlocks in the gallery.

## Event prizes

- Every prize an event pays as a virtual item is one the client can take: Mystery items are drawn, and chat sticker packs, gear skin boxes and Luxury Bay's Random Manjuu give what they hold. Some of them cut the claim's answer in the game.
- The medal of an event's sticker album counts its stickers.

## Admin panel

- An extension point lets a build give the panel the game's art: the official CDN no longer has the bundles that come inside the game's OBB.

## Upgrading

Replace the binary and the `data` folder, and update the game to 9.4.3; the database needs no migration.
