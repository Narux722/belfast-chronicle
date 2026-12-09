# Security

## Reporting a vulnerability

Please report security problems privately, through **Security → Report a vulnerability** on this repository (GitHub's private vulnerability reporting), not in a public issue. Say what is affected, how to reproduce it and which branch and commit you used. You should get a first answer within a few days.

## Scope

Belfast is a private server meant to run for one player on their own machine. What it assumes:

- Every listener binds to the loopback address by default (`127.0.0.1`): the game gateway, the game server and the admin panel. Exposing them to a network is a choice of whoever runs it.
- The admin panel has **no password unless you set one** (`--admin-password` or `BELFAST_ADMIN_PASSWORD`). It refuses requests whose `Host` is not its own and writes coming from other web pages, but anything that can reach its port can read and change the database.
- Purchases with real money are always refused: the server never tells the client a payment went through.
- `belfast hosts` changes the hosts file of an Android device the user points it at, through adb and with root; it keeps a copy first.

Problems in those areas are in scope: a way to reach the panel from another web page, a request that crashes the server or corrupts its database, a reply that makes the client contact the publisher's payment or account services, a path out of the data folder, and the like.

Out of scope: the game client itself, the publisher's services, and setups that expose the server to other machines without a password.

## Supported versions

Only the latest release gets fixes: the tips of `single-player` and `core`. A fix is made in `dev` or `core-dev` and comes out in a new release.
