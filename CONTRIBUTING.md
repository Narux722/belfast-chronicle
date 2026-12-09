# Contributing

Thanks for taking the time. This fork has two branches, and where a change goes depends on what it is.

| Branch | Holds | Send here |
|---|---|---|
| `core/main` | The **engine**: the server behaving as the official one does for the EN client, plus the extension points other code plugs into | Fixes and missing mechanics of the game as the official server runs it |
| `local/single-player` | The engine plus an optional **single-player layer** (event rotations, faster timers, bots, development aids), merged from `core/main` | Changes to the layer |

If you are not sure, open an issue first and ask.

## The engine (`core/main`)

- Behave as the official server does. Say where the behavior comes from in a comment: the client's Lua (the file and function), a client table, a capture, or a community wiki, in that order of weight. A value nobody documents is marked `no source` with what was chosen.
- Comments and messages in English, without names of private tools, documents or conversations.
- Nothing in the engine names the layer, not even in a comment. When the engine needs a point where other code can change its behavior, declare a function variable in the package's `motor_ext.go`, with a comment and the official behavior as its default, and call it from the engine with `// motor: an extension point (motor_ext.go)`.

## The layer (`local/single-player`)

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
- Don't include the game's assets, the client's code or anything taken from the publisher beyond the configuration tables the server already ships.

By contributing you agree that your work is licensed under the GPL-3.0, like the rest of the project.
