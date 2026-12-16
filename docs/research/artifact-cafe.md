# artifact.cafe: what they have, and what ArtifactA should build

Studied 2026-12-16. Sources: their public docs, `llms.txt`, changelog (July 4 to December 13, 2026), terms, and the
no-account demo at `/examples`. Nothing was posted to their service and no application code was read or copied.

**Use this for behaviour, not for material.** Build our own code, wording, icons and visuals. Their terms do not
restrict studying the product, but their code, copy, brand and agent skill are still theirs.

## Where we differ

|                           | artifact.cafe                                                                                                                                                       | ArtifactA                                                          |
| ------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------ |
| Hosting                   | Their cloud                                                                                                                                                         | Yours, open source                                                 |
| Price                     | Free for one publisher; Pro $12/month per workspace with one creator included                                                                                       | Free                                                               |
| Sign-in                   | Accounts, plus guests with no login                                                                                                                                 | Your SSO, service accounts                                         |
| Audit                     | View stats                                                                                                                                                          | Hash-chained record of who viewed what                             |
| Comments on a new version | Belong to the version they were made on. A comment on a part the author named follows it to the next version; their docs describe no re-attaching for anything else | Planned: every comment is re-attached, with its status shown (#48) |
| Folders                   | One flat level                                                                                                                                                      | Planned: nested, with inherited sharing (#47)                      |
| Formats                   | HTML, apps, Markdown, images, PDF, CSV                                                                                                                              | Same basics; planned Doc, Slides, Sheet, Canvas (#49 to #53)       |

Re-attaching every comment, named part or not, is our clearest planned advantage. It is not built yet.

## Gaps, in the order I would close them

Size: S = under a day, M = a few days, L = a week or more (human estimate).

### 1. Small, independent, worth doing soon

| Feature                                    | How theirs behaves                                                                                                                                                                                                                                            | Size |
| ------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---- |
| Markdown copy of any artifact              | Add `.md` to the URL, or send `Accept: text/markdown`. Includes title, version and URLs. Lets an agent read an artifact without scraping Needs stored source for Markdown artifacts                                                                           | M    |
| Version conflict check                     | The CLI remembers the version it started from. Publishing over a newer one fails with 409 and the current version number; `--force` overrides. Ours adds the new version on top with no warning, so the other person's changes drop out of the latest version | S    |
| `pull`                                     | Download any version, edit it, publish again. We store the rendered page, not the source (Markdown becomes HTML), so source storage has to come first                                                                                                         | M    |
| Version notes                              | One line per version on what changed. The API already stores one (`?note=`); the CLI and version list do not use it                                                                                                                                           | S    |
| Link to one thread                         | Opens the page at that thread                                                                                                                                                                                                                                 | S    |
| Review mode                                | Open, read-only, or off (no comment tools at all). Existing comments are kept                                                                                                                                                                                 | S    |
| Expiry                                     | `--expires-in 7d`, changeable later; access stops at the deadline                                                                                                                                                                                             | M    |
| `llms.txt` and an agent-ready error format | Errors carry a stable code, a message, `retryAfter` and a docs link                                                                                                                                                                                           | S    |

### 2. Add to Threads v2 (#48)

Already in #48: element, area and text comments, mentions, reactions, resolve/reopen, acknowledge, inbox, listening agent,
stable part names. Their product suggests these additions:

- **One tool, not three modes.** `P`, then click an element, drag a box, or select text. They merged separate tools into one
  in November.
- **Named parts that redraw.** The author names a part (theirs: `data-ac-part="map/store-12"`). If it is not on screen, the
  page gets an event so it can show it; otherwise the pin moves to the nearest named parent. This answers our open question
  about React pages that redraw. Our plan already has `data-part`; add the event and the parent fallback.
- **Agent status on the page:** listening, editing, publishing. It fades when the agent goes quiet.
- **Listening returns a batch.** It waits briefly after the first comment so a burst arrives together, and has a separate
  exit code for a timeout.
- **New version appears in place,** at the same scroll position. If you are mid-comment or on an old version, you get a
  banner instead.
- **Agent replies do not count as unread** unless they mention you.
- **Warning before publishing** if the new version removes something with an open comment, plus `--dry-run`.
- **Unsent comments survive** clicking away or reloading.
- **Images in comments,** readable by agents.
- **Deleted comments leave a marker** so replies under them survive.

### 3. Larger bets, each needs its own issue

| Feature                         | Why it matters                                                                                                                                                                                                         | Size |
| ------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---- |
| **MCP server**                  | Publish, read, comment and reply from Claude or ChatGPT with no shell. Already in PRODUCT.md for v2. Their agents cannot widen access directly: the tool returns an approval link for a person to open. Copy that rule | L    |
| **Search inside artifacts**     | Search by content, open at the passage, and let agents search too. Ours covers title, slug, label and email only                                                                                                       | L    |
| **Multi-file artifacts**        | Folder publishing with relative assets. Spec 8 exists, unscheduled. Several other features depend on it                                                                                                                | L    |
| **Shared data for an artifact** | Polls, sign-ups and forms that survive new versions, declared in a small file, with per-action access rules                                                                                                            | L    |
| **Guest comments**              | Comment on a link with only a name. Good for open source users; must be off by default for company installs                                                                                                            | M    |
| **Request access**              | Someone who is refused can ask, and the owner approves from Share. Must not reveal that a hidden artifact exists, because we return 404 on purpose                                                                     | M    |
| **npm packages in apps**        | Three.js, charts and so on, built on the server. They block packages under 7 days old and known malware, and never run install scripts. We vendor React only                                                           | L    |
| **Publish check**               | Script errors plus screenshots at desktop and phone width before sharing. Needs a headless browser, so an infrastructure decision                                                                                      | L    |

### 4. Skip

Billing, plan limits, creator seats, the hosted-brand badge, per-workspace web addresses, public galleries, five languages,
and password links (SSO and grants cover this better for our users).

## Risks to note

- Serving artifacts from a separate domain is standard for them (`*.artifactcafe.dev`). Our viewer still loads artifacts
  under the app's own policy (shortcut D2). Shared data and npm packages both raise the stakes, so do ADR-0008 first.
- "Agent on the page" (mention your agent, it replies, Apply publishes) is still experimental for them. Build the listening
  agent first.

## Suggested changes to the roadmap

1. After PR #54 merges: group 1 as a small 0.3.x release.
2. Update #48 with the group 2 list before its spec is written.
3. Open issues for MCP, content search, multi-file and shared data. MCP first: it opens ArtifactA to people without a shell.
