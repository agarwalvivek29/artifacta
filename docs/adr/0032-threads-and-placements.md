# 0032 — Threads, placements and per-artifact locking

**Date**: 2026-12-16
**Status**: Accepted
**Deciders**: Vivek Agarwal
**Spec**: [docs/specs/48-threads-v2.md](../specs/48-threads-v2.md)
**Issue**: #48
**Related**: amends [0014](./0014-artifact-comments.md) (comments pinned to one version, owner-only
resolve) and [0016](./0016-comment-threads.md); extends [0015](./0015-anchored-comments.md);
builds on [0009](./0009-postgres-store-adapter.md) and [0013](./0013-artifact-versioning.md).
0031 is reserved for folders (#47).

## Context

Comments are pinned to the version they were written on, can only quote text, and cannot be followed
by an agent. Publishing has a race that can replace the bytes of an immutable version. The service
runs with a file store or with Postgres and possibly several replicas.

## Decision

1. **New facts go in new records, never in new fields on existing ones.** 0.3.0 rejects stored records
   with unknown fields, so a single new field on `Comment` would stop a rollback. `Comment` stays as it
   is and remains the only authority on what was said and whether a thread is resolved. `Thread` and
   `CommentMeta` add to it. Old comments are threads already; there is no migration step. Readers ignore
   unknown fields from this release on.
2. **A placement records where a thread sits on one version** and how sure we are. The original
   anchor is never changed.
3. **The same anchor rules run on the server and in the browser,** kept equal by shared fixtures. No
   approximate matching. Browser results are never stored.
4. **Two locks per artifact: publish, then events.** Postgres advisory locks with separate keys, or
   mutexes in the file store. Every change to an artifact record takes the first. Every event takes the
   second as its first statement, so sequence order is commit order.
5. **Agents wait by polling an events table** every second inside a request of up to 50 s. It works with
   any number of replicas and with both stores. File store events live in memory.
6. **An agent is identified by a declared label, `via`,** which never grants anything.
7. **Anything an older server must not misread gets its own path,** because old servers ignore unknown
   query parameters.

## Consequences

### Positive

- Feedback survives publishing, and the publish race is gone.
- No new infrastructure, and no migration to run.

### Negative

- Facts about one comment are spread over up to three records.
- The publish race is fully closed only when no 0.3 replica is running.
- Two implementations of the anchor rules. The fixtures are the contract.
- A large upload holds the lock for its artifact, so a second publish to the same artifact waits.

### Neutral

- Content drawn by scripts is "pending" until someone opens the page.

## Alternatives Considered

### Store thread state on the root comment

Fewer tables, but placements and events need their own anyway, and the user chose a separate record
(plan decision D1).

### Postgres LISTEN/NOTIFY, or an in-memory bus

NOTIFY has no file store equivalent. An in-memory bus misses events on other replicas.

### A row lock on the artifact

Publishing updates that row from another connection while the lock is held, so it would wait for
itself.

### One lock for both publishing and events

A publish that writes an event would wait for itself, which Postgres cannot detect, and every comment
would wait for uploads.

### Claim the version number first, then write the blob

A crash in between leaves a version with no content and blocks the next publish.
