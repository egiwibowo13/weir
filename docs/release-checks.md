# Release checks for v0.1.0

Measured on a laptop (Intel Core Ultra 7 268V, 8 threads, WSL2, Docker Desktop), Go 1.27.5. Numbers vary
with the machine; run the commands again before a release.

## Vulnerability scans

| Check | Command | Result |
|---|---|---|
| Go dependencies and standard library | `govulncheck -mode=binary ./weir` | No vulnerabilities found |
| Dashboard dependencies | `pnpm --dir web audit` | No known vulnerabilities |

Source mode of `govulncheck` (`govulncheck ./...`) fails to load the packages at the time of writing, because
the released tool is built with Go 1.26 and the module needs Go 1.27. Scan the built binary instead:

```
go build -o weir ./cmd/weir
govulncheck -mode=binary ./weir
```

Install it with the project toolchain: `GOTOOLCHAIN=go1.27.5 go install golang.org/x/vuln/cmd/govulncheck@latest`.

## Load test

`python3 scripts/loadtest.py` starts the e2e Compose stack with a fast Go fake upstream
(`scripts/loadtest/mock`), then drives k6 at a fixed arrival rate. The baseline runs the same fake upstream on
the host, so the overhead is the difference of p95 latency between going through Weir and not. k6 and the
containers share one machine, so the numbers are indicative, not a capacity statement.

Request: one chat completion, no streaming, default `balanced` mode, packs global, Indonesia and secrets,
NER off, Postgres and Redis in containers. The "email masked" case has one email address that is tokenized.

Run: 600 req/s for 40 s each (target: at least 500 req/s and p95 overhead under 20 ms).

| Case | Achieved req/s | p50 | p95 | p99 | Failed |
|---|---:|---:|---:|---:|---:|
| Direct to fake upstream | 600 | 0.42 ms | 0.87 ms | 1.80 ms | 0% |
| Through Weir, plain | 600 | 1.70 ms | 4.25 ms | 13.18 ms | 0% |
| Through Weir, email masked | 600 | 1.99 ms | 5.50 ms | 16.49 ms | 0% |

p95 overhead: 3.4 ms plain and 4.6 ms masked. Both targets are met. A run at 500 req/s for 30 s gave 3.0 ms and
3.2 ms. The client reaches Weir through the Docker port proxy, so the overhead includes that hop.

Known outlier: each Weir case had a maximum latency of about 1.36 s (once per run, beyond p99). It is not yet
explained and was not investigated further.

## Detector scan time

`go test -run '^$' -bench BenchmarkScan32KB ./internal/modules/privacy` scans 32 KB with every built in detector
(NER off).

| Text | Time per scan |
|---|---:|
| Prose with few findings | 4.4 ms |
| Dense with identity numbers, emails, phones, cards and secrets | 11.7 ms |

The note in the plan (about 10 ms and 24 ms) was measured before the T22b and T22c changes. The scan is no
slower now. Under CPU load from the load test the same benchmark ran at 11 ms and 21 ms, so judge it on an idle
machine.

## Release commands

These were not run. Run them from a clean `main` after review:

```
git tag -s v0.1.0 -m "Weir v0.1.0"
git push origin main v0.1.0
docker build -f deploy/compose/Dockerfile -t ghcr.io/<owner>/weir:0.1.0 -t ghcr.io/<owner>/weir:latest .
docker push ghcr.io/<owner>/weir:0.1.0
docker push ghcr.io/<owner>/weir:latest
```
