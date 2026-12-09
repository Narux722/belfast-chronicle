## What changes

<!-- What the player (or whoever runs the server) sees, in one or two sentences. -->

## Where it goes

- [ ] `core/main`: the engine, behaving as the official server does
- [ ] `local/single-player`: the single-player layer

## Source

<!-- Engine changes: where the behavior comes from (the client's Lua file and function, a client table, a capture, a wiki page). -->

## How it was checked

- [ ] `go build ./...`, `go vet ./...` and `go test -short ./...`
- [ ] the same with `-tags core`
- [ ] `go run ./cmd/boundary`
- [ ] tested in the game (say how)
