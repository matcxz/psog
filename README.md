# psog

PS2 Online Gateway.

A DNS router for PlayStation 2 online revivals. One psog instance answers
DNS for the console and routes each old game hostname to the community
server that runs it again (DNAS, GameSpy), with per-game profiles when
different games belong to different revival providers.

Answers come from the revivals' own resolvers, so the console talks to the
real servers directly: NAT negotiation, server lists and DNAS certificates
keep working unchanged.

## Layout

- `cmd/psog` — entry point
- `internal/config` — runtime configuration
- `internal/catalog` — profiles and zone rules (JSON)
- `internal/dns` — DNS server (UDP and TCP) with cache
- `catalog` — routing data

## Usage

```sh
go build -o psog ./cmd/psog
sudo ./psog -config config.json
```

Set the console's primary DNS to the address psog listens on. Port 53 needs
root; `config.json` ships with `127.0.0.1:5353` for local testing.

Each profile can listen on its own address. Assign extra IPs to the host and
add a listener for the profile, then use that IP as DNS for the games that
need it.

## License

Academic Free License v3.0. See `LICENSE`.
