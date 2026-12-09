# Contributing

Thanks for taking the time. This fork has two products, the **engine** and the **single-player** setup built on it, and each has a branch where changes come in and a branch with what was released:

| Branch | Holds | Pull requests |
|---|---|---|
| `core-dev` | The **engine** being worked on: the server behaving as the official one does for the EN client, plus the extension points other code plugs into | **Engine changes go here**: fixes and missing mechanics of the game as the official server runs it |
| `dev` | The **single-player** setup being worked on: `core-dev` plus an optional layer (event rotations, faster timers, bots, development aids), merged from `core-dev` | **Layer changes go here** |
| `core` | The engine as last released (tags `core-vYYYY.MM.N`) | None: it moves only at a release |
| `single-player` | The single-player setup as last released, the repository's default branch (tags `vYYYY.MM.N`) | None: it moves only at a release, together with the client pack of the same tag |

A pull request goes to one of the two: if a change touches both the engine and the layer, open two (the engine one first). A pull request against `core` or `single-player` fails its `base-branch` check; change its base branch.

If you are not sure, open an issue first and ask. Questions about installing go to Discussions.

## How a pull request gets in

1. Fork, branch from `core-dev` or `dev`, and open the pull request against the same branch.
2. The checks run once a maintainer approves them for a first contribution: the build, vet and short tests of the whole tree and of the engine alone (`-tags core`), `go run ./cmd/boundary`, the back-office build and the base branch.
3. A maintainer reviews it; conversations have to be resolved.
4. It is squashed into one commit with the pull request's title as the message. You stay its author.
5. It reaches `core` or `single-player` with the next release; the release notes and `CHANGELOG.md` name it.

## The engine (`core-dev`)

- Behave as the official server does. Say where the behavior comes from in a comment: the client's Lua (the file and function), a client table, a capture, or a community wiki, in that order of weight. A value nobody documents is marked `no source` with what was chosen.
- Comments and messages in English, without names of private tools, documents or conversations.
- Nothing in the engine names the layer, not even in a comment. When the engine needs a point where other code can change its behavior, declare a function variable in the package's `motor_ext.go`, with a comment and the official behavior as its default, and call it from the engine with `// motor: an extension point (motor_ext.go)`.

## The layer (`dev`)

- A layer file is named `local_<something>.go` and starts with `//go:build !core`.
- It registers on the engine's extension points from an `init()`, and reads its settings from its own JSON file in `data/EN/server` with an `"enabled"` switch, read strictly (an unknown key turns the feature off with a line in the log).

## Before opening a pull request

```
go build ./... && go vet ./...
go build -tags core ./... && go vet -tags core ./...
go test -short ./...
go test -short -tags core ./...
go run ./cmd/boundary
```

- Add or update tests next to the code (`internal/game/*_test.go` and the like). Engine tests are named `TestEngine_`, `TestOracle_` (a value computed from the client) or `TestCharacterization_`; layer tests `TestLocal_`. Tests never use a real database, the network or an emulator.
- One topic per pull request. Describe what changes for the player and how you checked it (a test, a capture, a play session).
- Don't include the game's assets, the client's code or anything taken from the publisher beyond the configuration tables the server already ships. The client pack ([belfast-client-pack](https://github.com/Narux722/belfast-client-pack)) is built by the maintainers and takes no pull requests.

By contributing you agree that your work is licensed under the GPL-3.0, like the rest of the project.
