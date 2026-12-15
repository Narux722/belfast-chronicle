# core-v2026.12.5 — Juustagram

Released 2026-12-13 · EN client 9.4.82 (game 9.4.3) · previous: [core-v2026.12.4](core-v2026.12.4.md) · single-player builds: v2026.12.5 and v2026.12.6

## Juustagram

- The 663 posts the client keeps in its own tables (from December 2019 on) have the comments the commander can pick and the girls' answers, from those same tables. Before, the server didn't know them and the feed held the latest two dozen.
- The answers to the newer posts are written a few seconds after the comment, as in the game, instead of staying empty, and the four posts nobody had captured are there (Imperatritsa Mariya, Sinop, Molotov and Mecklenburg's Port Tale).
- The red envelopes of the group chats give their coins, once each: they gave nothing.
- As on the official server, a new commander's feed starts empty, and a post is pushed to whoever plays while it is new.

The answers to the 26 newest posts and those four posts are translated from another region's server, as a community wiki copies it: no English source has them. They are in files of their own (`juus_posts.wiki.txtpb`, `juus_option_replies.wiki.json`).

## Upgrading

Replace the binary; the database needs no migration.
