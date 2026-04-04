# Contentsquare Data Engineering — User reconciliation service

The original assignment statement is preserved in `REQUIREMENTS.md`.

HTTP service that ingests events, links them into logical users via shared `userIds`, and exposes precomputed metrics. The implementation is in Go (`cmd/server`, `internal/…`).

## Architecture

The codebase is split into four layers under `internal/`:

| Layer | Role |
|-------|------|
| **Domain** | Value types, validation, and pure predicates (e.g. bounced / cross-device definitions). No I/O, storage, or transport. |
| **Application** | Thin orchestration: forwards use cases to the store. Keeps entrypoints stable if persistence changes later. |
| **Infrastructure** | Authoritative in-memory state: bipartite indexes, connected-component labels, per-component aggregates, and global metric scalars. All graph walks and incremental accounting live here. |
| **API** | HTTP decoding/encoding and status mapping. Handlers stay thin; they do not encode reconciliation or metric rules. |

`cmd/server` wires dependencies and starts the listener.

## Core data model

The system stores a **bipartite relation** between **events** and **userIds**:

- Each event holds the authoritative row: `id`, `source`, `event` (display/buy), and the **full** current `userIds` list.
- A reverse index maps each `userId` to the set of events that currently reference it.

There is **no** primary adjacency structure between events. Two events are in the same **logical user** iff they are connected in the bipartite graph by alternating **event → userId → event → …** paths—that is, iff they share identifiers transitively through `userIds`. Equivalently, a logical user is one connected component of that bipartite graph, projected onto events.

## Reconciliation algorithm

**Collect (create-only)**  
If `id` is new, the event is inserted and the bipartite indexes are updated. The **rebuild set** is the union of all bipartite connected components that intersect the new event (computed by BFS in the current graph). For every distinct old component id touched by that set, global metrics are debited; component labels in the set are cleared; the set is repartitioned into new components with fresh ids; metrics are credited for each new component. Duplicate `id`: no-op (see API behavior).

**Update**  
For an existing event `E`:

1. **Old reachable set:** BFS from `E` on the graph **before** changing its `userIds`.
2. Apply the **full replacement** of `userIds` in the forward record and reverse index.
3. **New reachable set:** BFS from `E` on the graph **after** the change.
4. **Dirty seed** = union of old and new reachable sets; **expand** to the union of all bipartite components that intersect the seed (again, BFS on the current graph).
5. Subtract metric contributions for all **old** component ids appearing on that rebuild set; clear those labels; repartition the rebuild set; add contributions for each **new** component.

**Merges and splits**  
An update can **merge** components (new `userIds` link `E` to events that were previously disconnected) or **split** them (removing shared ids breaks former paths). Replacing the entire list is the general case: the graph can both gain and lose edges at `E` in one step, so the implementation must handle split and merge without assuming monotonic connectivity.

**Why not union-find as the primary strategy**  
Union-find excels at a growing sequence of **unions**; it does not model **edge deletion** or **full list replacement** cleanly. Here, each update can remove links arbitrarily, which invalidates prior partitions in ways that are easier to reason about with **explicit BFS over the current bipartite graph** on a bounded **rebuild set**, rather than maintaining a dynamic connectivity structure with complex invariants.

## Metrics strategy

Metrics are **not** recomputed by scanning all events on `GET /metrics`.

Each logical user (component) has a small **`ComponentStats`** aggregate (in infrastructure): display/buy counts (for bounced) and webpage/appscreen counts (for cross-device). **`domain.GlobalMetrics`** holds three scalars: `uniqueUsers`, `bouncedUsers`, `crossDeviceUsers`.

On each successful collect or update, after identifying the rebuild set:

- **Debit:** for each distinct old component id in that set, subtract its contribution from globals (unique: −1 per removed component; bounced/cross-device from predicates on stored stats), then drop the old stats.
- **Credit:** after repartitioning, for each new component, aggregate stats from authoritative event rows in that component only (local to the component, not the full store), then add to globals.

`GET /metrics` returns the precomputed struct—**O(1)** time and allocation.

## State kept in memory

Main structures in the store:

- `events`: `id →` authoritative event record (`source`, `event`, `userIds`).
- `byUser`: `userId →` set of `id` (bipartite reverse index).
- `eventComponent`: `id →` component id (derived).
- `components`: `componentId →` `ComponentStats` (derived).
- `domain.GlobalMetrics` (stored in the store): three integers (derived, denormalized for reads).

A monotonic `componentId` generator allocates new ids after each local rebuild.

## Tradeoffs

The design favors **correctness and a clear recomputation boundary** over a more sophisticated dynamic connectivity structure. Local BFS on a **closure of the dirty region** is straightforward to test, matches the assignment semantics (logical user = bipartite component), and avoids subtle bugs from partially updated union-find or incremental structures under arbitrary edge removal. Cost is extra work proportional to the size of affected components, which is acceptable for an in-memory service and typical assignment scale.

## Complexity

Let **V** be the number of events in the rebuild set and **E** the number of bipartite edges incident to those events in the current graph (roughly O(sum of `userIds` lengths in the set)).

| Operation | Notes |
|-----------|--------|
| **Collect** | BFS to form rebuild set, then partition and aggregate within it—**O(V + E)** for the touched region; **O(1)** extra for globals update per old/new component count. |
| **Update** | Two reachability scans before/after the edge change, plus one rebuild pass on the expanded set—still **O(V + E)** on the affected subgraph. |
| **GET /metrics** | **O(1)** read of stored scalars. |

Worst-case rebuild can involve a large component; that reflects the true cost of reconciling a dense cluster, not an artificial full-store scan on every read.

## Validation and API behavior

**`POST /collect` and `POST /update`** always respond with **HTTP 200** for normal POST handling. Invalid or non-mutating input is **dropped silently** (no error body contract):

- Malformed JSON or unreadable body → no state change.
- Collect: missing/invalid fields or enum values → no state change; **`userIds` must be non-empty** and **each entry must be a non-empty string**; **duplicate `id`** → no state change.
- Update: missing/invalid payload (e.g. missing or empty `userIds`, or any empty string in the list), or **unknown `id`** → no state change.

Wrong HTTP method on a route may yield **405**; the “always 200” rule applies to **invalid bodies and semantic no-ops** on collect/update, not to method misuse.

**`GET /metrics`** returns JSON with `uniqueUsers`, `bouncedUsers`, `crossDeviceUsers` as defined in the API section below.

---

## API

All endpoints listen on the configured address (default `:8080`).

### `POST /collect`

Accepts a **single** JSON object. Creates the event if `id` is new. Does nothing if `id` already exists.

```json
{
  "id": "...",
  "source": "webpage|appscreen",
  "event": "display|buy",
  "userIds": ["..."]
}
```

| Field | Type | Description |
|-------|------|-------------|
| `id` | string | Unique event identifier |
| `source` | string | `webpage` or `appscreen` |
| `event` | string | `display` or `buy` |
| `userIds` | array of strings | Full list of user identifiers for this event |

**Response:** always `HTTP 200` for invalid body or duplicate `id` (silent drop). See [Validation and API behavior](#validation-and-api-behavior).

### `POST /update`

Accepts a **single** JSON object. Replaces the full `userIds` list for an existing event.

```json
{
  "id": "...",
  "userIds": ["..."]
}
```

| Field | Type | Description |
|-------|------|-------------|
| `id` | string | Existing event |
| `userIds` | array of strings | New full list (replaces previous) |

**Response:** always `HTTP 200` for invalid body or unknown `id` (silent drop). See [Validation and API behavior](#validation-and-api-behavior).

### `GET /metrics`

Returns aggregated metrics as JSON:

```json
{
  "uniqueUsers": 0,
  "bouncedUsers": 0,
  "crossDeviceUsers": 0
}
```

- **uniqueUsers:** number of logical users (connected components in the bipartite event–`userId` graph).
- **bouncedUsers:** logical users with exactly one `display` event and no `buy` events.
- **crossDeviceUsers:** logical users with at least one `webpage` event and at least one `appscreen` event.

## AI usage

Generative AI was used selectively as a support tool during the development of this assignment, mainly for reviewing design options, exploring edge cases, and refining parts of the code and tests.

The final solution, including the architecture, implementation choices, validation rules, and performance verification, was reviewed manually end to end. I can explain all parts of the submitted code and the reasoning behind them.

## Run

```bash
go run ./cmd/server
```

Optional: `ADDR` environment variable overrides the listen address (default `:8080`).

## Test

```bash
go test ./...
```
