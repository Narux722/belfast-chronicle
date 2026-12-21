# Unreleased

On `core-dev`, not released yet · EN client 9.4.85 (game 9.4.3) · previous: [core-v2026.12.10](core-v2026.12.10.md)

This file becomes the next version's when it is released.

## Fixed

- **Daily missions already claimed came back after logging in again.** The game adds to its list, at zero, every daily the server does not name, and the login only named the ones still to claim: the claimed ones showed as new and could be neither done nor claimed. They now arrive as claimed ([#4](https://github.com/Narux722/belfast-chronicle/issues/4)). The same went for the "Daily Random Missions" row of the UR exchange pages, which read 0/0.

## Upgrading

Replace the binary; the database needs no migration.
