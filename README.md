# psog

PS2 Online Gateway.

A standalone network gateway for PlayStation 2 online play. It answers DNS for
game server names and forwards the game's traffic to community revival servers,
so a player only configures one DNS address instead of one per game.

psog is not a loader and does not replace OPL, RiptOPL, Neutrino or any frontend.
Any setup can use it by pointing the console's DNS at the machine running psog.

## Layout

- `cmd/psog` — entry point
- `internal/config` — configuration file loading
- `internal/catalog` — game and revival catalog (JSON)
- `internal/dns` — DNS server
- `internal/proxy` — traffic forwarding to revival servers
- `catalog` — game and revival data

## Usage

```sh
go build -o psog ./cmd/psog
./psog -config config.json
```

## License

Academic Free License v3.0. See `LICENSE`.
