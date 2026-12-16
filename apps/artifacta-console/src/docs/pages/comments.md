---
title: Comments
section: Using ArtifactA
order: 3
summary: Discuss an artifact beside the text you are talking about, reply, resolve, and comment from the CLI or API.
---

Anyone who can open an artifact can comment on it. Comments sit in the margin next to the text they are about, so a review reads like a marked-up document.

## Reading discussions

Text that has a discussion attached is highlighted in the artifact. Each discussion appears as a card in the right margin, level with its text.

- When two cards would overlap, they stack downward in the order their text appears.
- Only the discussion you open expands to show its replies and the reply box. The others stay collapsed.
- Press **Esc** to close the open discussion.

### The "N open" list

The **N open** button in the viewer header lists every discussion on the version you are looking at, including:

- resolved discussions,
- comments on the whole artifact, which have no highlighted text,
- discussions whose text is no longer in this version of the page.

Click one to jump to it. You can also start a comment on the whole artifact from this list.

## Starting a discussion

There are two ways to point at the text you mean:

1. **Select text** in the artifact, then click **Comment**.
2. **Hover** a paragraph, heading, list item or table cell, then click the comment button that appears in the left gutter.

The composer opens in the margin at that line, with the text you picked highlighted. Write your comment and press **Cmd+Enter** (macOS) or **Ctrl+Enter** (Windows, Linux) to post it, or click the post button.

To comment on the artifact as a whole rather than on specific text, open the **N open** list and start one there.

Comments can be up to 4,000 characters.

## Replying and resolving

Open a discussion to see its replies and the **Reply** box. Replies are one level deep: everyone replies to the discussion, not to each other's replies.

The artifact's owner can **Resolve** a discussion once it is dealt with. A resolved discussion leaves the margin but stays in the **N open** list, marked as resolved. In the viewer, only the owner can resolve. From the CLI or API, so can the person who started it.

## Narrow screens

On screens narrower than about 1100 pixels there is no room for a margin. Instead, a thin strip beside the text shows a count bubble wherever there is a discussion. Tap a bubble to open that discussion just under its text.

## Comments and versions

A comment belongs to the version it was made on. Comments on `v2` are not shown when you open `v3`. To read them, pick `v2` in the version picker.

This keeps every comment next to the exact text it was about. When you publish a new version to address feedback, the new version starts clean, and the old discussion stays with the old version.

## PDFs and images

On PDFs and images, comments apply to the whole file. They appear in the **N open** list rather than pinned to a spot. Pins on a specific page or area are planned for version 0.4.0.

## Comment from the CLI

Assistants and scripts can take part in a review from the command line.

```bash
# Comment on the whole artifact (latest version)
artifacta comment add <slug> "The Q3 total looks off; check the EU rows."

# List all comments, with replies indented under their discussion
artifacta comment ls <slug>

# Reply to a discussion
artifacta comment add <slug> "Fixed in v3." --reply <comment-id>

# Resolve a discussion (owner only)
artifacta comment resolve <slug> <comment-id>
```

`comment ls` prints each comment's ID, version, author, tags such as `[resolved]` and `[anchored]`, and text:

```text
k3Jd9QpL2mXa7VtR  v2  priya@example.com [anchored]  The Q3 total looks off.
  ↳ Pq8sN1cW4yZe6HbU  v2  sam@example.com  Fixed in v3.
```

To wait for feedback and answer it, use `artifacta threads`; see [Reviewing with an assistant](/docs/agents#reviewing-with-an-assistant).

The CLI comments on the whole artifact. To attach a comment to specific text, use the HTTP API and send an `anchor` with the quoted text.

## Comment from the HTTP API

`POST /artifacts/<slug>/comments` with a JSON body:

```json
{
  "body": "This number should be 1,204.",
  "version": 2,
  "anchor": {
    "quote": "Total signups: 1,240",
    "prefix": "Weekly summary. ",
    "suffix": " across all regions"
  }
}
```

- `quote` is the exact text to highlight. `prefix` and `suffix` are a few characters before and after it (up to 64 each), which help find the right occurrence if the quote appears more than once.
- `version` is optional and defaults to the latest version.
- To reply, send `parent_id` instead of `anchor`.

See [HTTP API](/docs/api#comments) for the full reference.

## Good to know

- Comments are visible to everyone who can open the artifact. If you narrow the visibility, people who lose access also lose access to the comments.
- Comments cannot be edited or deleted.
