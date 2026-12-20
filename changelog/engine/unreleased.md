# Unreleased

On `core-dev`, not released yet · EN client 9.4.85 (game 9.4.3) · previous: [core-v2026.12.8](core-v2026.12.8.md)

This file becomes the next version's when it is released.

## Fixes

- The four hidden paws of To You, My Hero (Le Fantasque's Romantic Journey) give their reward, one Guardian's Heart: the page marked it as claimed and nothing arrived.
- A console that stops reading no longer stops the server. On Windows, a click on the console window selects text and freezes whatever the program writes: every request waited for its log line, the game could not reconnect, and not even the orderly stop finished. The log now gives up on a line after a second, goes on to the files and says how many lines the console missed; the server also turns the window's mouse selection off while it runs, and puts it back when it stops.
- The seven rounds of an event's minigame give 15 UR vouchers each, 105 in all, when the event's UR exchange page lists the minigame as one of their sources (To You, My Hero; Alliance Before the Hagiobull): the rounds only gave the prize the client shows for the day.

## Server

- A request with task events reads the commander's ships once for the three passes that work progress out from them afterwards (the research catch-up tasks, the tasks whose progress is a state, the META ships' missions); each read the whole dock again. With a real database of 639 ships that part of the request goes from 11.5 to 9.3 ms. What it computes is the same: a test compares the facts and the progress of every task both ways.

## Upgrading

Replace the binary; the database needs no migration.
