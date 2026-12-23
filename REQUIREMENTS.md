# Requirements

## Goal

Build an HTTP service that ingests a stream of events from web pages and mobile apps, works out which events belong to the same logical user, and answers aggregate questions about those users at any moment.

## Events

| Field | Allowed values |
| --- | --- |
| `id` | Non-empty string, unique per event |
| `source` | `webpage` or `appscreen` |
| `event` | `display` or `buy` |
| `userIds` | Non-empty list of non-empty identifiers |

The identifiers attached to one event are only the ones known at that moment, so they may be a partial view of the user.

## Identity rule

Two events that share at least one identifier belong to the same user. The relation is transitive: with `[a, b]`, `[b, c]` and `[c, d]`, all three events belong to one user.

## Endpoints

| Endpoint | Behavior |
| --- | --- |
| `POST /collect` | Stores a new event (`id`, `source`, `event`, `userIds`) |
| `POST /update` | Replaces the complete `userIds` list of an existing event (`id`, `userIds`) |
| `GET /metrics` | Returns `uniqueUsers`, `bouncedUsers` and `crossDeviceUsers` |

Both `POST` endpoints answer `200` with an empty body. Invalid messages, including updates for unknown event IDs, are dropped silently.

An update can merge users that were separate, or split one user into several. Metrics must reflect the new grouping.

## Metrics

| Metric | Definition |
| --- | --- |
| `uniqueUsers` | Number of logical users |
| `bouncedUsers` | Users with exactly one `display` event and no `buy` event |
| `crossDeviceUsers` | Users with events from both `webpage` and `appscreen` |

## Constraints

* Storage is in memory, using standard data structures only. No databases, caches, or libraries that emulate them.
* No library may do the storage or reconciliation work.
* Data arrives as a stream, so the design must process events incrementally.
* Answers must be correct first, and response latency should be low, both for ingestion and for metric reads.
* Memory is limited, so store only what is needed.
* Collection, validation and aggregation should be clearly separated in the code.
