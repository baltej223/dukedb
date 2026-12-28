# DukeDB tests

Run commands from the repository root. The network tests require permission to open loopback sockets. The Go suite starts its own nodes.

| Command | What runs |
|---|---|
| `go test ./...` | Go tests and fuzz seeds |
| `go test -race -count=1 ./...` | A fresh run with data race detection |
| `go test -short ./...` | Skips the three-process test, still uses localhost |
| `go test -v -run '^TestThreeNodeCluster$' ./internal/api` | Three-node integration scenario |
| `go test -cover ./...` | Package statement coverage, excluding work in child processes |
| `go test -run '^$' -fuzz '^FuzzValueCodec$' -fuzztime 30s ./internal/transport` | Generates new inputs for the value codec |

The [Go workflow](../.github/workflows/go-tests.yml) runs `go test -race ./...` on every push.

## Go test inventory

| Test source | What it checks |
|---|---|
| [Storage](../internal/storing/storing_test.go) | Missing keys, overwrites, empty and binary values, repeated deletion, counts and concurrent operations on distinct keys |
| [Cluster](../internal/cluster/cluster_test.go) | Duplicate peer IDs, address updates, removal, replacement, independent snapshots and concurrent membership changes |
| [Routing](../internal/routing/router_test.go) | Fixed key owners, one-node rings, replica order, wraparound and replication factors larger than the cluster |
| [Wire protocol](../internal/transport/protocol_test.go) | Exact GET wire format, request and response round trips, membership messages, redirect destinations, malformed headers, invalid base64 and value codec fuzzing |
| [Protocol regressions](../internal/transport/protocol_regression_test.go) | Empty PUT values, missing versus empty GET responses and unsuccessful rejection and redirect flags |
| [TCP framing](../internal/transport/server_test.go) | Fragmented messages, premature EOF, invalid lengths and invalid payloads using an in-memory connection |
| [HTTP handlers](../internal/api/server_test.go) | Health, rejected methods, invalid JSON, missing keys, successful reads, writes and overwrites |
| [Node state](../internal/node/node_test.go) | Stale and duplicate gossip, membership versions, suspicion removal, join acknowledgements, pending replies, timeouts, send failure cleanup and local replica placement |
| [Network requests](../internal/node/network_test.go) | Two concurrent GETs answered in reverse order, timeout probes, PONG generation, membership sync and GET/PUT redirect retries using a scripted TCP peer |
| [Error handling](../internal/dukerror/handler_test.go) | Error classification and preservation of the original cause |
| [Logging](../log/log_test.go) | Output ordering and formatting after flushing |
| [Random helpers](../scripts/rand_test.go) | String lengths and alphabets, numeric bounds, sampling without replacement and input preservation |

## Three-node integration test

[TestThreeNodeCluster](../internal/api/cluster_test.go) starts three Go test processes with independent stores, production HTTP handlers and real TCP messaging. Test-only endpoints inspect local state and trigger gossip and failure checks.

1. B joins A, then C joins A. Verify B learns about C through gossip from A.
2. Write key `c` through B. Check the local stores directly. C owns the key, A has the replica and B has no copy.
3. Overwrite the value and verify both copies and reads through A and B.
4. Stop C. Verify B retrieves the latest value from A after the connection to C fails.
5. Mark C as suspected on B and trigger a peer check. Verify B removes C and advances its membership version.

This exercises a controlled failure. Automatic detection by the periodic checker and cluster-wide recovery remain unverified.

## Existing JavaScript client tests

The [JavaScript CI jobs](../.github/workflows/ci.yml) start the DukeDB executable separately. These scripts require Bun, dependencies installed in `tests/` and running nodes.

- [single.js](single.js) connects on port 9000, writes `hello` and checks that reading it returns `world`.
- [cluster.js](cluster.js) connects to five endpoints on ports 9000–9004, writes 1,000 keys sequentially and verifies every value.

## Untested scenarios

- Network partitions and split-brain scenarios.
- Automatic node rejoining.
- Multiple simultaneous node failures.
- Long-running cluster stability.
- Large-scale concurrent client workloads.
- Data migration and rebalancing.
- Persistence and crash recovery.
