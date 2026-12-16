---
title: Service accounts and API keys
section: Agents and automation
order: 2
summary: Give CI jobs and bots their own identity and API key, instead of a person's sign-in.
---

A CI job or bot should not publish as whichever person last signed in on the machine. Give it a **service account**: a named, non-human identity with its own API keys.

- It is recorded in the audit log as `sa:<name>`.
- It owns what it publishes, so it can update its own artifacts and set their visibility.
- Its keys can be revoked one at a time, or all at once by disabling the account.

## Who can manage service accounts

Only admins can create accounts and keys. Your administrator decides who is an admin by listing sign-in groups (`ARTIFACTA_SA_ADMIN_GROUPS`) or email addresses (`ARTIFACTA_SA_ADMIN_EMAILS`). If neither is set, service-account management is off on this deployment. See [Self-hosting](/docs/self-hosting#service-accounts).

Admin commands use your CLI sign-in, not the browser. If the server says your login has no groups claim, run `artifacta login {{ORIGIN}}` again and retry.

## Create an account and a key (admin)

```bash
artifacta sa create ci-reports --description "Nightly reports"
artifacta sa key create ci-reports --ttl 90d --description "GitHub Actions"
```

The key is printed once:

```text
API key created for service account ci-reports.
  id:      Hk3p9sQd2LmV
  expires: 2027-03-16

  afa_...
```

Copy it straight into the CI system's secret store. ArtifactA keeps only a hash of it and cannot show it again.

Account names use 2 to 63 lowercase letters, digits or hyphens, starting with a letter or digit. A name is never reused, even after the account is disabled.

`--ttl` is required. The allowed lifetimes are `30d`, `90d` and `never`, unless your administrator changed the list.

## Use the key in a job

Set two environment variables and run the CLI as usual:

```bash
export ARTIFACTA_BASE_URL={{ORIGIN}}
export ARTIFACTA_API_KEY=afa_...          # from your secret store

artifacta publish report.html                         # private to the service account
artifacta publish --visibility org report.html        # on everyone's dashboard
artifacta publish --visibility link report.html       # anyone with the link, unlisted
```

When `ARTIFACTA_API_KEY` is set, the CLI uses it instead of any stored sign-in, and needs no `artifacta login`. `artifacta whoami` shows `sa:<name> (service account, via ARTIFACTA_API_KEY)`.

To update the same artifact on each run, publish it once, keep its slug in your pipeline config, and use:

```bash
artifacta publish --update <slug> report.html
```

### Example: GitHub Actions

```yaml
- name: Publish report
  env:
    ARTIFACTA_BASE_URL: https://artifacta.example.com
    ARTIFACTA_API_KEY: ${{ secrets.ARTIFACTA_API_KEY }}
  run: artifacta publish --update "$REPORT_SLUG" report.html
```

### Choosing a visibility for bot output

A private artifact owned by a service account can only be opened by that account, so a person cannot see it in the browser. For reports people should read, publish with `--visibility org`, or `--visibility link` if it should stay off everyone's dashboard. The service account can also share with people: `artifacta share <slug> <email>`.

### Calling the API directly

The key works as a bearer token on the HTTP API:

```bash
curl -X POST "{{ORIGIN}}/artifacts?title=report.html&visibility=org" \
  -H "Authorization: Bearer $ARTIFACTA_API_KEY" \
  -H "Content-Type: text/html; charset=utf-8" \
  --data-binary @report.html
```

See [HTTP API](/docs/api).

Keys work only as a bearer token. A service account cannot sign in to the browser console.

## Keep keys safe

- Store keys only in a secret store. Never commit them, print them in logs or paste them into chat.
- Use one key per place it is used, with a description, so you can revoke one without breaking the others.
- Prefer `30d` or `90d` keys and rotate them.

## Rotate, revoke and disable (admin)

```bash
artifacta sa list                        # all accounts
artifacta sa key list ci-reports         # keys and their status
artifacta sa key revoke ci-reports <key-id>
artifacta sa disable ci-reports
```

`sa key list` shows each key's status:

| Status    | Meaning                                                                                   |
| --------- | ----------------------------------------------------------------------------------------- |
| `active`  | Valid, and used (or created) within the last 90 days                                      |
| `stale`   | Valid, but not used in the last 90 days; a key never used counts from when it was created |
| `expired` | Past its lifetime; no longer works                                                        |
| `revoked` | Revoked by an admin; no longer works                                                      |

To rotate a key: create a new one, put it in the secret store, check the job works, then revoke the old one.

Revoking takes effect immediately. **Disabling** an account is permanent: all its keys stop working at once. Its artifacts stay at their current visibility, but nobody can edit them afterwards.

`sa list` and `sa key list` accept `--json` for scripts. `sa key create` accepts `--json` too.

## Troubleshooting

| Message                                                     | Meaning                                                         |
| ----------------------------------------------------------- | --------------------------------------------------------------- |
| `ARTIFACTA_API_KEY does not look like an artifacta API key` | The value does not start with `afa_`. Check the secret.         |
| `401 Unauthorized`                                          | The key is wrong, revoked, expired, or its account is disabled. |
| `404` on `artifacta sa ...`                                 | Service-account management is not enabled on this deployment.   |
| `forbidden: service-account admin only`                     | You are not in an admin group or on the admin email list.       |
