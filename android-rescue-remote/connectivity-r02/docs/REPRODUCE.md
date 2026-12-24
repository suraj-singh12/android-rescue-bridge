# Reproduce R0.2

Run every command from the prototype directory (`android-rescue-remote/connectivity-r02/` once the patch is applied). Nothing requires an account, a deployment or internet access beyond package registries.

## Setup

```bash
go version                     # 1.25+
node --version                 # 20+
(cd relay-worker && npm ci)    # wrangler 4.177.0 + workerd, from package-lock.json
go build -o bin/ ./cmd/...
```

`relayproc` starts `relay-worker/node_modules/.bin/wrangler dev --local` itself. It sets `WRANGLER_SEND_METRICS=false`, `DO_NOT_TRACK=1` and a private `XDG_CONFIG_HOME`, so wrangler neither logs in nor sends telemetry.

## Tests

```bash
go vet ./...
go test ./...            # 17 tests; relay tests skip if workerd is unavailable
go test -race ./...
```

## Qualification suites

```bash
./bin/arr-qualify --out evidence/run --trials 3 --suites all       # about 30 minutes on 8 cores
./bin/arr-qualify --out evidence/quick --quick --suites all        # smoke run, about 6 minutes
python3 scripts/summarize.py evidence/run > evidence/run/SUMMARY.md
```

| Suite | What it does |
|---|---|
| `doctor` | R0.1 hypotheses, real-network STUN probes of the current environment |
| `nat` | 8 phone × 5 desktop network models × 3 modes × trials |
| `impair` | Latency, loss and bandwidth on direct and relayed paths |
| `resilience` | Blackouts, network changes, relay cut and blackhole |
| `relayfail` | Relay down, simulated quota, process kill, byte budget, ciphertext tap, impostor |
| `large` | 1 GiB, separate processes, interruption at 40% |
| `concurrency` | 10 and 25 parallel process pairs |
| `bench` | Raw Pion data-channel and relay throughput |

Relay tuning experiments: prefix the run with `ARR_RELAY_WINDOW_KIB=1024 ARR_RELAY_MSG_KIB=128`, for example.

## Manual demonstration (two terminals plus the relay)

```bash
# terminal 1: relay
(cd relay-worker && WRANGLER_SEND_METRICS=false XDG_CONFIG_HOME=$PWD/.wrangler-home \
  npx wrangler dev --local --port 8787 --ip 127.0.0.1)

# terminal 2: phone (prompts the owner on stdin with the desktop key and code)
./bin/arr-phone --synthetic /tmp/arr-phone --relay ws://127.0.0.1:8787 --loopback --invite-file /tmp/arr-invite

# terminal 3: desktop
./bin/arr-desktop --invite-file /tmp/arr-invite --loopback --list DCIM:Camera \
  --get DCIM:Camera/IMG_0001.jpg --out /tmp/arr-recovered
```

Or run everything in one go: `bash scripts/demo.sh`.

## Candidate benchmarks (delivery package `bench/`)

- **iroh:** `bench/iroh/README.md`. Needs cargo with crates.io access, about 1 minute per release build. Run `python3 run_bench.py`.
- **libdatachannel:** `bench/libdatachannel/README.md`. Run `npm ci && (cd turnserver && go build -o turnserver .) && node run.mjs 3 direct relay relay-ip1 && node summarize.mjs`.

## Android cross-compile check

```bash
GOOS=android GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -checklinkname=0" -o /tmp/arr-phone-android-arm64 ./cmd/arr-phone
```

`-checklinkname=0` is required by `github.com/wlynxg/anet`, which Pion uses for Android interface enumeration, on Go 1.23 and later. `android/arm` and `android/amd64` need cgo and the NDK.
