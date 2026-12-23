# Identity Reconciliation Service

[![CI](https://github.com/azamir911/identity-reconciliation-service/actions/workflows/ci.yml/badge.svg)](https://github.com/azamir911/identity-reconciliation-service/actions/workflows/ci.yml)

An in-memory HTTP service written in Go that reconciles events into logical users through shared identifiers and maintains aggregate metrics incrementally.

The core challenge is dynamic graph connectivity: replacing an event's complete identifier list can merge previously separate users, split an existing user into multiple components, or do both in one update.

See [REQUIREMENTS.md](REQUIREMENTS.md) for the problem definition.

## Highlights

* Bipartite event-to-identifier graph
* Correct merge and split handling after full identifier replacement
* Incremental component metrics with O(1) metric reads
* Thread-safe in-memory store protected by an RWMutex
* Thin HTTP and application layers around isolated domain logic
* Deterministic and randomized consistency tests
* Race detector coverage in continuous integration

## Architecture

```mermaid
flowchart LR
    HTTP[HTTP API] --> App[Application service]
    App --> Store[In-memory store]
    Store --> Events[Event index]
    Store --> Users[Identifier reverse index]
    Store --> Components[Component labels and stats]
    Components --> Metrics[Global metrics]
```

| Layer | Responsibility |
| --- | --- |
| Domain | Value types, validation, metric predicates, and response models |
| Application | Stable use-case boundary between transport and storage |
| Infrastructure | Graph indexes, connectivity, component rebuilding, and incremental metrics |
| API | HTTP decoding, validation mapping, and JSON responses |

## Data Model

The service stores a bipartite graph:

* Event nodes contain an event ID, source, event type, and the full current identifier list.
* Identifier nodes connect all events that reference the same identifier.
* A logical user is one connected component of the graph, projected onto events.

Connections are transitive. Two events belong to the same logical user even when they do not share an identifier directly, as long as an alternating event-to-identifier path connects them.

## Reconciliation Strategy

### Collect

A new event is added to the forward and reverse indexes. The store identifies every connected component touched by the event, removes the old metric contributions for that region, repartitions it, and credits the new components.

Duplicate event IDs are treated as idempotent no-ops.

### Update

Updating an event replaces its identifier list completely:

1. Find the reachable set before changing the indexes.
2. Remove old reverse-index edges and add the new edges.
3. Find the reachable set after the change.
4. Expand the union into a graph-closed rebuild region.
5. Remove old component contributions, repartition the region, and add the new contributions.

This handles arbitrary edge deletion and insertion without relying on union-find, which is not a natural fit for dynamic splits.

## Metrics

`GET /metrics` returns:

```json
{
  "uniqueUsers": 0,
  "bouncedUsers": 0,
  "crossDeviceUsers": 0
}
```

* `uniqueUsers` is the number of connected components.
* `bouncedUsers` counts components with exactly one display event and no buy events.
* `crossDeviceUsers` counts components containing both webpage and appscreen events.

Metrics are precomputed per component and maintained during local rebuilds. Reads are O(1) and do not scan all events.

## API

### `POST /collect`

```json
{
  "id": "event-1",
  "source": "webpage",
  "event": "display",
  "userIds": ["user-7", "device-12"]
}
```

Creates a new event. Duplicate IDs and invalid messages are acknowledged without mutating state, matching fire-and-forget ingestion semantics.

### `POST /update`

```json
{
  "id": "event-1",
  "userIds": ["user-7", "device-99"]
}
```

Replaces the event's complete identifier list.

### `GET /metrics`

Returns the current aggregate metrics as JSON.

## Run

```bash
go run ./cmd/server
```

The service listens on `:8080` by default. Set `ADDR` to override it.

```bash
ADDR=:9090 go run ./cmd/server
```

## Validation

```bash
make check
```

The validation target runs formatting verification, `go vet`, unit and integration tests, and the race detector.

The test suite includes:

* Validation and HTTP behavior
* Multi-hop identifier reconciliation
* Component merges and splits
* Full-list replacement semantics
* Incremental metrics compared with naive full recomputation
* Fixed-seed randomized mutation workloads
* Store invariant checks after every mutation

## Complexity

Let V be the events in the affected rebuild region and E the identifier edges incident to them.

| Operation | Complexity |
| --- | --- |
| Collect or update | O(V + E) for the affected region |
| Metrics read | O(1) |
| Memory | O(total events + identifier edges + components) |

A worst-case update can touch a large connected component. The implementation keeps that cost on writes so metric reads remain constant time.

## Tradeoffs

The store is intentionally in memory. A production distributed version would require durable event storage, partitioning, idempotency across processes, replay, observability, and a strategy for coordinating component ownership.

## Project Layout

```text
cmd/server/              Process wiring and HTTP server
internal/api/            HTTP transport and integration tests
internal/application/    Use-case boundary
internal/domain/         Validation and metric definitions
internal/infrastructure/ Graph indexes, reconciliation, and consistency tests
```

## License

MIT
