---
title: Sharing and access
section: Using ArtifactA
order: 2
summary: The four visibility levels, inviting people by email, link sharing, custom subdomains, and what others can do.
---

Every artifact has one **visibility** level that decides who can open it. Only the owner can change it. New artifacts are always `private`.

## Who can see what

| Visibility | Who can open it                                | Listed on dashboards             | Sign-in needed |
| ---------- | ---------------------------------------------- | -------------------------------- | -------------- |
| `private`  | Only the owner                                 | Owner's only                     | Yes            |
| `invited`  | The owner and the people they invited          | Owner's (see the note below)     | Yes            |
| `org`      | Everyone in your organization who is signed in | Everyone's, under **Across org** | Yes            |
| `link`     | Anyone who has the link                        | Owner's only                     | No             |

> **Note:** ArtifactA does not send invitation emails. After you invite someone, send them the link. People invited by email address may not see the artifact under **Shared with me** on their dashboard, so the link is the reliable way in.

Anyone who is not allowed to open an artifact sees "not found", exactly as if it did not exist. Denied attempts are still recorded in the audit log.

### About link visibility

`link` means no sign-in. The protection is the network your organization runs ArtifactA on (usually a VPN) plus the link itself, which contains a long random slug that cannot be guessed. Use it for low-sensitivity pages you want to drop into chat or a ticket without asking people to sign in.

Views of a `link` artifact are still recorded, but without a name when the viewer is not signed in.

> **Warning:** Anyone who gets a `link` URL can open it and pass it on. Do not use `link` for personal data or anything confidential. Use `invited` or `org`.

## Share from the browser

Open the artifact and click **Share** (owner only). Every change applies as soon as you make it; there is no Save button.

- **Add people by email.** Type a colleague's address (for example `name@company.com`) and press **Enter**. Separate several addresses with commas. They can open it right away, after signing in.
- **People with access** lists you (the owner) and everyone you added. Click **×** next to someone to remove their access.
- **General access** sets who else can open it:

| Choice                            | Same as                                     | Who can open it                                     |
| --------------------------------- | ------------------------------------------- | --------------------------------------------------- |
| **Restricted**                    | `private`, or `invited` once you add people | You and the people listed                           |
| **Everyone at your organization** | `org`                                       | Anyone who signs in; it appears on their dashboards |
| **Anyone with the link**          | `link`                                      | Anyone on your network with the link, no sign-in    |

- **Copy link** copies the artifact's `{{ORIGIN}}/a/<slug>` link.
- **Site address** appears when General access is **Anyone with the link** and your deployment has subdomain hosting. It shows the artifact's own address (see [Custom subdomains](/docs/sharing#custom-subdomains)) with a **Copy** button, and lets you claim a custom name.

Adding someone to an artifact that only you can open shares it with them straight away. Removing the last person makes it private to you again.

## Share from the CLI

```bash
# Invite someone by email (sets visibility to invited)
artifacta share <slug> priya@example.com

# Remove their access
artifacta unshare <slug> priya@example.com

# Set the visibility directly
artifacta visibility <slug> org
artifacta visibility <slug> link
artifacta visibility <slug> private
```

`public` is accepted as another name for `link`.

> **Note:** `artifacta share` always sets the visibility to `invited`. If the artifact was `org` or `link`, sharing with one person narrows it to just the owner and the invitees. Run `artifacta visibility <slug> org` afterwards if you want it open to everyone again.

You can also set the level when you publish, with `artifacta publish --visibility <level> <file>`.

## Inviting by email

An invite is tied to an email address. The person can open the artifact once they sign in with an account that has that verified email. They do not need to have used ArtifactA before.

Removing a person's access does not change the visibility. Switching an `invited` artifact to `private` hides it from everyone you invited, and switching it back to `invited` restores their access.

## Custom subdomains

If your administrator configured a root domain for subdomain hosting, every artifact can also be addressed as its own site:

- automatically at `https://<slug>.<root-domain>`
- or at a name you claim, such as `https://q4-report.<root-domain>`

Claim a name from the CLI:

```bash
artifacta label <slug> q4-report
```

or from the **Site address** section of the Share dialog (with General access set to **Anyone with the link**).

Rules for names:

- lowercase letters, digits and hyphens, 1 to 63 characters
- no hyphen at the start or end
- not a reserved name such as `www`, `api`, `app`, `admin`, `login`, `docs`, `help` or `artifacta`
- not already claimed by another artifact

A subdomain serves only the artifact's file: `/` is the latest version and `/v/<n>` is version `n`. It uses the same access check as the normal link, and since there is no sign-in on a subdomain, it is meant for `link` artifacts. Anything else shows "not found" there.

If subdomain hosting is not enabled, `artifacta label` still records the name and prints the normal `/a/<slug>` link.

## What other people can do

| Action                                   | Owner | Anyone who can view |
| ---------------------------------------- | ----- | ------------------- |
| Open the artifact and its older versions | Yes   | Yes                 |
| Read and add comments, reply             | Yes   | Yes                 |
| Resolve a discussion                     | Yes   | No                  |
| Change visibility, invite, remove people | Yes   | No                  |
| Edit the title and description           | Yes   | No                  |
| Publish a new version                    | Yes   | No                  |
| Claim a subdomain name                   | Yes   | No                  |

Ownership does not transfer. An artifact published by a [service account](/docs/service-accounts) is owned by that account.

## Deleting

There is no delete command. To take an artifact out of circulation, set it to `private`.
