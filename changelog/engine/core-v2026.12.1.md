# core-v2026.12.1 — security fixes

Released 2026-12-10 · EN client 9.3.397 (game 9.3.23) · previous: [core-v2026.12.0](core-v2026.12.0.md) · single-player build: v2026.12.1

## Security

- The client's own login (its username and password panel) keeps each password as a salted PBKDF2-SHA256 hash instead of a plain SHA-256. An account made before still logs in, and that login moves it to the new hash; logging in through that panel takes about 0.1 s more. The Yostar login doesn't change.
- Numbers read from the game's tables are checked to fit before they are narrowed to a smaller type.
- The admin panel no longer pulls an old `gh-pages` (and its `glob`) through one of its build libraries; the built panel is the same.

## Documentation

- The credits no longer point at a repository that is gone.

## Upgrading

Replace the binary; the database needs no migration.
