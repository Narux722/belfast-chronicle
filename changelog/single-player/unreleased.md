# Unreleased

On `dev`, not released yet · engine: [unreleased](../engine/unreleased.md) · EN client 9.4.85 (game 9.4.3) · previous: [v2026.12.9](v2026.12.9.md)

This file becomes the next version's when it is released.

## Server

### Static bots

- 945 new fleets, 1,229 in all, and each belongs to one bot: the 284 of before were shared by the 450, and two of the four rivals of a list could show the same one. The bots keep their names, guilds and places; some have another level, to match their ships.
- The fleets of the stronger half are what players play: the ones that led the exercises from 2017 to 2026, the ones recommended for each role and each faction, and ships of similar worth put together by role, with the gear recommended for each class. Their strength was measured as before, in the game's own combat. The fleets of beginners are still random, with starting gear.
- META ships can be in a bot's fleet, with every repair made.
- The exercise page follows the standings while you play. The game asks for them once, at login, so a session left open showed the place and the rivals' scores it began with until the next exercise. The server now sends them again, at most once a minute, when your place or one of your rivals changed. The rivals stay the same ones.
- The season in course is worked out again with the new fleets, so the first start may move the bots' scores once.

### Fixes

- A mini-event replayed from the gallery is no longer taken off the Events panel when its tasks are all claimed (`finished_pages.json`). Its page is where you confirm it is over, so hidden it stayed the one in course, and the gallery answered "Finish the current active mini-event before replaying another one". One that got stuck comes back to the panel, ready to confirm.

## Engine

Unchanged since [core-v2026.12.9](../engine/core-v2026.12.9.md), but for a new extension point: what runs after a commander is sent its exercise season.

## Upgrading

To be written with the release.
