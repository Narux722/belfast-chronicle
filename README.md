# Belfast

A private server reimplementation of [Azur Lane](https://en.wikipedia.org/wiki/Azur_Lane), written in Go. It works with the official mobile clients without jailbreak or root.

![Packet progress](https://cdn.molly.sh/belfast/implem.png)

## About this fork

This is a modified version of [catgirl-systems/belfast](https://github.com/catgirl-systems/belfast), released under the same license, the GNU General Public License v3.0 (see [LICENSE](LICENSE)). The changes were made from November 2026 on, on top of upstream commit `8eaa50b8`.

How to install and run it is in [INSTALL.md](INSTALL.md). What they change for someone playing is listed in [CHANGELOG.md](CHANGELOG.md). In the code:

- a line changed in one of upstream's files carries a `// motor:` comment that says why, and where the behavior comes from (a client script or table, a wiki page);
- the files added to the engine hold what the client expects and upstream did not answer yet, with the same kind of source in their comments;
- optional single-player conveniences are kept out of the engine. Where a branch carries them, they are files named `local_*.go`, each with a switch in its own file under `data/EN/server`, and they reach the engine only through the extension points declared in each package's `motor_ext.go`. `go build -tags core ./...` builds the server without them.
