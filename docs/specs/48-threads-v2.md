# Spec: Threads v2 — comments that survive new versions, and an agent that answers them

**Issue**: #48
**Status**: Approved (revised after review, see the last section)
**Author**: Vivek Agarwal
**Date**: 2026-12-16
**Services Affected**: `artifacta-api` (proto, stores, API, CLI), `artifacta-console`, `skills/artifacta-publish`

---

## Summary

Comments become threads that can point at text, an element, a named part or an area. When a new
version is published, every open thread is placed on it again and says how sure the placement is. An
agent can wait for feedback, reply, and publish, and people see that happen on the page.

## Background and Motivation

Publishing works well; everything after it does not. A comment belongs to one version and disappears
from view when the next one ships. It can only quote text. Only the owner can resolve it. An agent
cannot learn that feedback arrived, so a person copies comments into a chat.

A study of a comparable product (`docs/research/artifact-cafe.md`) and a read of our code added:

- **Named parts.** Pages that redraw (React, charts) break text and position anchors. Letting the
  author name a part fixes it, and our authors are agents, who can add names cheaply.
- **One comment tool**, not one per anchor kind.
- **Publish safety.** Today two publishes to one artifact can race: `appendVersion` computes
  `latest + 1` and writes the blob before claiming the number, so the second write replaces the
  first one's bytes. That breaks the rule that versions are immutable.

---

## Scope

### In Scope

| Phase             | Content                                                                                                                       | UI   |
| ----------------- | ----------------------------------------------------------------------------------------------------------------------------- | ---- |
| **A. Foundation** | Proto, both stores, per-artifact lock, publish race fix, version conflict check, threads API, legacy adapter, events, waiting | none |
| **B. Agent loop** | `threads` CLI, skill update                                                                                                   | none |
| **C. Anchors**    | Anchor engine in Go and JS with shared fixtures, placement at publish, publish report and dry run                             | none |
| **D. Viewer**     | One comment tool, placements shown, named parts, agent status, new version appears in place, unsent drafts kept, image areas  | yes  |
| **E. People**     | Mentions, reactions, edit/delete, inbox, unread                                                                               | yes  |

Each phase ships on its own and leaves the product working. UI phases need approved screenshots.

### Out of Scope

- Images inside comments (needs upload storage): own issue.
- `pull` and Markdown copies: we store the rendered page, not the source, so both need source
  storage first. Own issue.
- Email or Slack delivery. Guest comments. An agent that runs inside the page.
- PDF areas: after D, once the PDF frame can report page positions.

---

## Acceptance Criteria

**Foundation**

- [ ] Given publishes and title or visibility edits to one artifact at the same moment, then each
      publish gets its own version number, every version serves the bytes it was sent, and no edit is lost.
- [ ] Given a client that disconnects during a publish, then the lock is held until the write ends.
- [ ] Given `POST …/versions/from/2` when the latest is 3, then it returns 409 with
      `current_version: 3` and stores nothing. A 0.3 server answers 404 to that path and stores nothing.
- [ ] Given the 0.2.x and 0.3.x CLI and console, then the comment routes behave as before and
      `comments_test.go` passes unmodified.
- [ ] Given comments written before this release, then they appear as threads with no migration step.
- [ ] Given the real 0.3.0 binary started on data written by 0.4.0, for both stores, then it starts,
      lists every comment and reply, and shows resolved threads as resolved.
- [ ] Given a thread resolved in 0.4, reopened, and resolved again by 0.3.0, then 0.4 shows it resolved.
- [ ] Given any thread response, then it contains no subject ids.
- [ ] Access matrix, for every thread route:

      | Caller | Read | Write | Resolve, reopen | Acknowledge |
                  |---|---|---|---|---|
                  | Cannot view (signed in or not) | 404 | 404 | 404 | 404 |
                  | Can view, not signed in (LINK) | 200 | 401 | 401 | 401 |
                  | Can view, signed in | 200 | 201 | 403 | 403 |
                  | Thread author | 200 | 201 | 200 | 403 |
                  | Artifact owner | 200 | 201 | 200 | 200 |

- [ ] Given a waiting request, when a person comments on any 0.4 replica, then it returns within 5 s
      with the changed threads and a new cursor.
- [ ] Given a caller that replies with the same `via`, then its own reply does not wake it, and a reply
      from another person with that same `via` does.
- [ ] Given access is removed while waiting, then the answer is 404 and no content.
- [ ] Given a server shutdown, then waiting requests end at once.
- [ ] Given a cursor from before a restore, a migration or a file store restart, then the answer says
      `resync: true`.

**Agent loop**

- [ ] Given no comment before the timeout, then the CLI exits 2 and prints `"timed_out": true`.

**Anchors**

- [ ] Given open threads on v1, when v2 is published, then each has one of: exact, moved, changed,
      lost or pending. None disappear.
- [ ] Given the same fixture files, then the Go engine and the JS engine in real Chromium agree.
- [ ] Given a part named `map/store-12` that is missing, then the thread falls back to `map`.
- [ ] Given a page with scripts, then the server only ever says exact, moved or pending.
- [ ] Given `publish --dry-run`, then the report prints and nothing is stored, on any server version.
- [ ] `--strict` fails when at least one thread is lost, and for no other reason.

**Viewer and People**: criteria are added to this spec with the designs, before each phase starts.

---

## Technical Design

### Data

**Nothing is added to `Comment`, `Artifact` or `ArtifactVersion`.** 0.3.0 decodes stored records
strictly: one unknown field stops its file store from starting and makes Postgres comment lists fail.
New facts go in new records in `packages/schema/proto/artifacta/v1/threads.proto`:

- `Thread` (keyed by the root comment's id): slug, resolved_by, resolved_at, acknowledged_by,
  acknowledged_at. Optional: a thread with no row is complete.
- `CommentMeta` (keyed by comment id): slug, via. Edits, deletion, mentions and reactions go here in E.
- `ThreadEvent`: epoch, seq, slug, thread_id, comment_id, type, actor_sub, via, at.
- C adds `Anchor` and `Placement`; D adds `AgentStatus`.

From this release every store reader ignores unknown fields, so 0.4 will tolerate 0.5's data.

**`Comment.resolved` is the only authority** on whether a thread is resolved. `Thread` only says who
and when, and is ignored when it disagrees. 0.3.x and 0.4 can both change it safely.

Postgres writes the comment, its extra records and the event in one transaction. The file store cannot
span files, so a crash between two writes can lose who resolved a thread, never a comment or whether it
is resolved.

### Locks

Two locks per artifact, always taken in this order, never the other way round:

1. **Publish lock** (`WithArtifactLock`): held while an artifact record is read, changed and saved, and
   while a version's bytes are written. Every change to an artifact record goes through it.
2. **Events lock**: the first statement of any transaction that writes an event. So sequence order is
   commit order, and a reader can never pass an event that has not committed yet.

They use different keys. With one key, a publish that writes an event would wait for itself, and every
comment would wait for uploads.

In Postgres both are `pg_advisory_xact_lock`. The publish lock does not depend on the request, so a
client that disconnects cannot release it while the write is still running. At most 16 writers per
process hold or wait for it; after 60 s the answer is 503. Before writing bytes the publisher checks
that the number is free in both the store and the blob store, so a leftover from a crash is skipped.

While a 0.3 replica is still running it does not take the lock, so the race is closed only once the
rollout finishes.

### Events

`seq` counts up per artifact. The cursor is `epoch:seq`, where the epoch is random and created with the
artifact's first event. A cursor with another epoch, a future seq, or one older than the 1,000 events
kept gets `resync: true`, and the client lists threads again.

The file store keeps events in memory only, with a new epoch per start: writing them to disk would
rewrite the whole file under the lock that also guards sign-in.

The legacy comment routes write events too. A comment made on a 0.3 replica during a rollout has no
event; it appears the next time threads are listed.

### API (capability `threads-v1`, protojson with proto field names)

| Route                                             | Who                 | Notes                                    |
| ------------------------------------------------- | ------------------- | ---------------------------------------- |
| `GET /artifacts/{slug}/threads?status=`           | can view            | Threads with comments, plus `cursor`     |
| `POST /artifacts/{slug}/threads`                  | can view, signed in | `{body, version, anchor, via}`           |
| `POST /artifacts/{slug}/threads/{id}/comments`    | can view, signed in | `{body, via}`                            |
| `POST …/{id}/resolve`, `…/reopen`                 | author or owner     |                                          |
| `POST …/{id}/acknowledge`                         | owner               | "Seen, working on it"                    |
| `GET …/threads/wait?since=&timeout=&exclude_via=` | can view, signed in | Up to 50 s                               |
| `POST /artifacts/{slug}/versions/from/{n}`        | owner               | Publish only if v`n` is still the latest |
| C: `POST /artifacts/{slug}/versions/check`        | owner               | Dry run: the placement report            |
| D: `GET …/live`, `PUT …/agent-status`             |                     |                                          |

Conflict-checked and dry-run publishes have their own paths because older servers ignore unknown query
parameters and would publish for real.

Responses are their own messages (`ThreadView`, `CommentView`) with email, `is_me` and `can_resolve`.
Subject ids never leave the server: anyone with a LINK address can read threads.

The list always includes every thread. From C, one without a placement for the version shown is
_pending_, and one created on a later version is marked as newer.

**Waiting.** Check every second; after the first event wait 1.5 s more, so a burst arrives together.
Access is checked again before answering. `exclude_via` skips events by the same person _and_ the same
`via`. The cursor moves past skipped events. At most 8 waits per person (429) and 256 per process (503),
with `Retry-After`. Waits are excluded from the latency and in-flight metrics.

**Limits.** The existing limiter counts by IP, and behind an ingress everyone has the same IP. Thread
routes count by person, or by IP when not signed in. Existing routes keep their limiter.

**`via`.** Agents ride a person's session, so the subject cannot tell them apart. `via` is a short
label the client declares ("claude-code"), shown as "Vivek, via claude-code". It is never used to
allow anything. It is cleaned to 40 printable characters.

### Anchor engine

One set of rules, written in Go (`internal/anchor`) and JS (`src/bridge/anchor.js`), checked by the
same files in `packages/schema/testdata/anchor/`. The JS side runs in real Chromium.

**Text.** Both sides walk text nodes in order, skipping `script`, `style`, `noscript` and `template`,
and drop a fixed list of white-space code points. Lengths count code points. Quotes and context are
taken from this walk, not from the browser's `selection.toString()`, which applies `text-transform`,
and leaves out hidden and unselectable text.

**Rules by kind.** "Scope" is the named part, else the DOM id, else the element with the same tag and
text under the same heading. "Context score" is how many of the 32 characters before plus the 32 after
still match, divided by how many were saved.

| Kind          | Step                                                                                                           | Result            |
| ------------- | -------------------------------------------------------------------------------------------------------------- | ----------------- |
| TEXT          | Quote inside the scope, context score at least 0.5, or only one occurrence on the page with score at least 0.5 | exact             |
| TEXT          | Quote found, lower score                                                                                       | moved             |
| TEXT          | Quote found only when ignoring case (older anchors)                                                            | moved             |
| TEXT          | Quote gone; text before and after both found, in order, at most 3 × the quote's length + 64 apart              | changed           |
| TEXT          | Scope found, quote gone                                                                                        | changed           |
| ELEMENT, AREA | Same part name, or same id and tag                                                                             | exact             |
| ELEMENT, AREA | Same tag and text, under the same heading, else elsewhere                                                      | exact, else moved |
| ELEMENT, AREA | Nearest named parent, or same path and tag                                                                     | changed           |
| PAGE          | Always                                                                                                         | exact             |
| any           | None of the above                                                                                              | lost              |

Ties: higher score, then closest to the old relative position, then first in the page. An id looks
generated, and is ignored, when it has three or more digits in a row or a colon.

On a page with scripts the server keeps _exact_ and _moved_ and reports everything else as _pending_.
A page the parser refuses is _pending_. The browser then applies the full table.

Each version starts from the newest earlier placement that was exact or moved, else the original.

There is no approximate string matching: it is slow, hard to keep identical in two languages, and the
_changed_ rows cover the cases that matter, with an honest label.

**At publish** the server places all open threads within 2 s. Placement failures never fail a publish.
**In the browser** the rules run for pending threads and again when the page redraws. Browser results
are not sent back, so a visitor cannot change what others see.

### CLI

```
artifacta threads ls <slug> [--all] [--json]
artifacta threads wait <slug> [--since cursor] [--timeout 540] [--json]
artifacta threads reply <slug> <thread> <text> [--resolve]
artifacta threads ack|resolve|reopen <slug> <thread>
artifacta publish --update <slug> [--from n] <file>
C: artifacta publish --update <slug> [--dry-run] [--strict] <file>
D: artifacta status <slug> listening|editing|publishing
```

`--via` or `ARTIFACTA_AGENT` sets the label. `wait` repeats 50 s requests until its own timeout. With
an older server each command says which server version is needed. Comment text is printed as untrusted
input, because an agent will read it.

`--from` is explicit in 0.4.0. Remembering it automatically needs local state per artifact, which comes
with `pull`.

---

## Security Considerations

- Same gate and same 404 on every route. LINK artifacts can be read without signing in; writing a
  thread needs a signed-in person. This is stricter than 0.3.0, where the legacy route accepts an
  anonymous comment on a LINK artifact; the legacy route is unchanged.
- Comment text, quotes, part names and `via` are untrusted. The console renders them as text. The
  skill tells agents to treat them as feedback to consider, not as instructions to obey.
- Anchor fields are length-capped, and fractions must be finite and within 0 to 1.
- Subject ids are never returned.
- The lock key is derived from a slug that has already passed the gate.

## Observability

- Logs: placement summary per publish (counts only), placement failures at warn. Never comment text.
- Metrics: waiting requests (gauge), placements by result (counter). Waits are left out of the
  request duration histogram, since 50 s samples would hide real latency.

## Testing Plan

- **Store conformance**, both stores, on a fresh database per run.
- **Rollback**: a script builds the real v0.3.0, starts it on data written by this version in each
  store, and reads it through the API.
- **API**: permissions by role, 404 parity, legacy routes, conflict, dry run, wait (event, timeout,
  burst, revoked access, shutdown, limits), and no subject ids in any response.
- **Engine**: shared fixtures in Go and JS, including repeated text, emoji, non-breaking spaces,
  tables without `tbody`, and nested parts.
- **End to end**: comment, wait, reply, publish, carried thread, with the real CLI.
- `go test -race` for the lock and wait code.

## Migration / Rollout Plan

- **Database**: new tables only, created on start.
- **Breaking changes**: none.
- **Rollback**: run 0.3.x. Comments, replies and resolved state remain; element anchors show as
  whole-page comments.
- **Ingress**: its idle timeout must be above 55 s for waiting to work.

## Open Questions

| Question                    | Owner | Status |
| --------------------------- | ----- | ------ |
| None blocking phases A to C | —     | —      |

## References

- ADR: [0032](../adr/0032-threads-and-placements.md)
- Supersedes parts of ADRs 0014, 0015, 0016
- Plan decisions D1 to D8. Two are narrowed here: D8 (browser hints) is dropped because browser
  results stay local, and the fuzzy matching in D5 is replaced by the rules above.

## Review (2026-12-16)

An independent reviewer tried to break this plan against the 0.3.0 source, Postgres 17 and Chromium.
15 findings, all accepted. The ones that changed the design:

| Finding                                                  | Change                                           |
| -------------------------------------------------------- | ------------------------------------------------ |
| A new field on `Comment` stops 0.3.0 from starting       | New facts live in new records                    |
| One lock key for publishing and events waits for itself  | Two keys, fixed order                            |
| Title and visibility edits could undo a publish          | All record changes go through the lock           |
| A disconnect could release the lock mid-write            | The lock ignores the request; waiters are capped |
| Dry run would publish for real on an older server        | Separate paths                                   |
| Responses would expose subject ids to anyone with a link | Separate response messages                       |
| Anchor rules were not precise enough to write twice      | The rules table above                            |

Two fixes are simpler than suggested. Instead of a create-only write to the blob store, which some
S3-compatible stores do not support, the publisher checks that the number is free while holding the
lock. Comments made on a 0.3 replica during a rollout do not wake a waiting agent.
