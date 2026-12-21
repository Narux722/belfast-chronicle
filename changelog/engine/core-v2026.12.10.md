# core-v2026.12.10 — An extension point after the exercise season

Released 2026-12-20 · EN client 9.4.85 (game 9.4.3) · previous: [core-v2026.12.9](core-v2026.12.9.md) · single-player build: v2026.12.10

## For builds on top of the engine

- A new extension point, `exerciseInfoSentExt`: it runs after a commander is sent its exercise season.

## Upgrading

Replace the binary. The `data` folder doesn't change for the engine, the version pin stays at 9.4.85 and the database needs no migration.
