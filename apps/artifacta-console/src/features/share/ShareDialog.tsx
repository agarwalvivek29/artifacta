import { useEffect, useState } from "react";
import {
  addGrant,
  getArtifact,
  removeGrant,
  setLabel,
  setVisibility,
} from "../../api/artifacts";
import { ApiError } from "../../api/client";
import { useConfig } from "../../app/session";
import { Avatar } from "../../components/Avatar";
import { Button } from "../../components/Button";
import { Dialog } from "../../components/Dialog";
import { Icon } from "../../components/Icon";
import { useToast } from "../../components/Toast";
import {
  checkLabel,
  generalFrom,
  normalizeVis,
  splitEmails,
  validEmail,
  visibilityFor,
  type GeneralAccess,
  type SharePerson,
  type Visibility,
} from "./rules";
import s from "./ShareDialog.module.css";

type Saved = {
  slug: string;
  title: string;
  root: string;
  vis: Visibility;
  label: string;
  owner: string;
  people: SharePerson[];
};

/**
 * The one Share dialog (dashboard and viewer), modelled on Google Drive: add
 * people by email, see who has access, pick the general access level. Each
 * action is its own confirmation (choosing an option, pressing Enter, the
 * remove button), so it applies at once; there is no Save step.
 */
export function ShareDialog({
  slug,
  open,
  onClose,
  onChanged,
}: {
  slug: string | null;
  open: boolean;
  onClose: () => void;
  onChanged?: () => void;
}) {
  const toast = useToast();
  const cfg = useConfig();
  const org = cfg.data?.orgName || "your organization";
  const [saved, setSaved] = useState<Saved | null>(null);
  const [typed, setTyped] = useState("");
  const [typedErr, setTypedErr] = useState("");
  const [busy, setBusy] = useState(false);
  const [labelDraft, setLabelDraft] = useState("");

  const load = (s: string) =>
    getArtifact(s).then((m) => {
      const next: Saved = {
        slug: m.slug,
        title: m.title || m.slug,
        root: m.root_domain || "",
        vis: normalizeVis(m.visibility),
        label: m.label || "",
        owner: m.owner_email || "",
        people: (m.grantees || []).map((g) => ({
          id: g.id,
          email: g.email || g.sub || g.id,
        })),
      };
      setSaved(next);
      setLabelDraft(next.label);
      return next;
    });

  useEffect(() => {
    if (!open || !slug) return;
    let alive = true;
    setSaved(null);
    setTyped("");
    setTypedErr("");
    load(slug).catch(() => {
      if (!alive) return;
      toast("Could not load sharing settings");
      onClose();
    });
    return () => {
      alive = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, slug]);

  /** Runs one change, then reloads the saved state (also after a failure). */
  const apply = async (work: () => Promise<string>, failMsg: string) => {
    if (!saved || busy) return;
    setBusy(true);
    try {
      toast(await work());
      onChanged?.();
    } catch {
      toast(failMsg);
    } finally {
      await load(saved.slug).catch(() => undefined);
      setBusy(false);
    }
  };

  const general = saved ? generalFrom(saved.vis) : "restricted";

  const changeGeneral = (g: GeneralAccess) => {
    if (!saved || g === general) return;
    const next = visibilityFor(g, saved.people.length);
    setSaved({ ...saved, vis: next }); // show the choice at once
    apply(async () => {
      await setVisibility(saved.slug, next);
      return g === "restricted"
        ? "Only people with access can open this now"
        : g === "org"
          ? `Everyone at ${org} can open this now`
          : "Anyone with the link can open this now";
    }, "Couldn't change general access");
  };

  const addTyped = (text: string) => {
    if (!saved) return;
    const emails = [...new Set(splitEmails(text))];
    if (emails.length === 0) return;
    const bad = emails.filter((e) => !validEmail(e));
    if (bad.length) {
      setTyped(text.trim());
      setTypedErr(`Not an email address: ${bad.join(", ")}`);
      return;
    }
    const have = new Set([
      saved.owner.toLowerCase(),
      ...saved.people.map((p) => p.email.toLowerCase()),
    ]);
    const fresh = emails.filter((e) => !have.has(e));
    setTyped("");
    setTypedErr("");
    if (fresh.length === 0) {
      toast(
        emails.length === 1
          ? `${emails[0]} already has access`
          : "They already have access",
      );
      return;
    }
    apply(
      async () => {
        for (const e of fresh) await addGrant(saved.slug, e);
        // Restricted with people means "invited"; a private artifact opens to them.
        if (saved.vis === "private") await setVisibility(saved.slug, "invited");
        return fresh.length === 1
          ? `${fresh[0]} can now view`
          : `${fresh.length} people can now view`;
      },
      `Couldn't add ${fresh.join(", ")}`,
    );
  };

  const remove = (p: SharePerson) => {
    if (!saved) return;
    apply(async () => {
      await removeGrant(saved.slug, p.id);
      // The last person gone: restricted means private again.
      if (saved.vis === "invited" && saved.people.length === 1)
        await setVisibility(saved.slug, "private");
      return `Removed ${p.email}`;
    }, `Couldn't remove ${p.email}`);
  };

  const copyLink = () => {
    if (!saved) return;
    const u = `${window.location.origin}/a/${saved.slug}`;
    navigator.clipboard?.writeText(u).catch(() => {});
    toast("Link copied");
  };

  return (
    <Dialog
      open={open}
      onClose={onClose}
      eyebrow="Share"
      title={saved ? `Share “${saved.title}”` : "Loading…"}
      width={520}
      footer={
        <>
          <Button icon={<Icon name="link" size={14} />} onClick={copyLink}>
            Copy link
          </Button>
          <Button variant="primary" onClick={onClose}>
            Done
          </Button>
        </>
      }
    >
      {saved && (
        <>
          <section className={s.group}>
            <label htmlFor="share-people" className="sr-only">
              Add people by email
            </label>
            <div className={`${s.adder} ${typedErr ? s.adderBad : ""}`}>
              <input
                id="share-people"
                type="text"
                inputMode="email"
                placeholder="Add people by email, then press Enter"
                value={typed}
                autoComplete="off"
                spellCheck={false}
                disabled={busy}
                onChange={(e) => {
                  setTypedErr("");
                  const v = e.target.value;
                  // A comma or semicolon finishes an address (pastes too).
                  if (/[,;]\s*$/.test(v) && v.trim()) addTyped(v);
                  else setTyped(v);
                }}
                onKeyDown={(e) => {
                  if (e.key === "Enter") {
                    e.preventDefault();
                    addTyped(typed);
                  }
                }}
              />
            </div>
            {typedErr && <p className={s.hintBad}>{typedErr}</p>}
          </section>

          <section className={s.group}>
            <h3 className={s.label}>People with access</h3>
            <ul className={s.people}>
              {saved.owner && (
                <li>
                  <Avatar email={saved.owner} />
                  <span className={s.who}>
                    <span className={s.email}>{saved.owner}</span>
                  </span>
                  <span className={s.role}>Owner</span>
                </li>
              )}
              {saved.people.map((p) => (
                <li key={p.id}>
                  <Avatar email={p.email} />
                  <span className={s.who}>
                    <span className={s.email}>{p.email}</span>
                  </span>
                  <span className={s.role}>Can view</span>
                  <button
                    type="button"
                    className={s.removeBtn}
                    aria-label={`Remove ${p.email}`}
                    title="Remove access"
                    disabled={busy}
                    onClick={() => remove(p)}
                  >
                    <Icon name="close" size={14} />
                  </button>
                </li>
              ))}
            </ul>
          </section>

          <section className={s.group}>
            <h3 className={s.label}>General access</h3>
            <div className={s.general}>
              <span
                className={`${s.genIcon} ${s[`gen_${general}`]}`}
                aria-hidden="true"
              >
                <Icon
                  name={
                    general === "restricted"
                      ? "lock"
                      : general === "org"
                        ? "person"
                        : "link"
                  }
                  size={16}
                />
              </span>
              <div className={s.genText}>
                <label htmlFor="share-general" className="sr-only">
                  General access
                </label>
                <select
                  id="share-general"
                  className={s.genSelect}
                  value={general}
                  disabled={busy}
                  onChange={(e) =>
                    changeGeneral(e.target.value as GeneralAccess)
                  }
                >
                  <option value="restricted">Restricted</option>
                  <option value="org">Everyone at {org}</option>
                  <option value="link">Anyone with the link</option>
                </select>
                <p className={s.genDesc}>{generalDesc(general, org)}</p>
              </div>
            </div>
          </section>

          {saved.root &&
            (general === "link" ? (
              <SiteAddress
                saved={saved}
                labelDraft={labelDraft}
                setLabelDraft={setLabelDraft}
                onClaimed={(v) => setSaved({ ...saved, label: v })}
              />
            ) : (
              <p className={s.siteHint}>
                <Icon name="link" size={13} />A site address on{" "}
                <span className="mono">{saved.root}</span> is available with
                “Anyone with the link”.
              </p>
            ))}
        </>
      )}
    </Dialog>
  );
}

function generalDesc(g: GeneralAccess, org: string) {
  if (g === "restricted")
    return "Only people with access can open it, after signing in.";
  if (g === "org")
    return `Anyone at ${org} who signs in can open it. It appears on their dashboards.`;
  return "Anyone on your network with the link can open it, without signing in. It isn't listed on dashboards.";
}

/**
 * Subdomain hosting (ADR-0017): {label|slug}.{root} serves the artifact as its
 * own site. Subdomains can't ask for sign-in, so this is offered with
 * "Anyone with the link". Claiming a name is its own explicit action.
 */
function SiteAddress({
  saved,
  labelDraft,
  setLabelDraft,
  onClaimed,
}: {
  saved: Saved;
  labelDraft: string;
  setLabelDraft: (v: string) => void;
  onClaimed: (v: string) => void;
}) {
  const toast = useToast();
  const [busy, setBusy] = useState(false);
  const label = checkLabel(labelDraft, saved.label);
  const host = `${saved.label || saved.slug}.${saved.root}`;
  const url = `${window.location.protocol}//${host}`;
  const copy = () => {
    navigator.clipboard?.writeText(url).catch(() => {});
    toast("Site address copied");
  };
  const claim = async () => {
    const v = labelDraft.trim().toLowerCase();
    setBusy(true);
    try {
      await setLabel(saved.slug, v);
      onClaimed(v);
      toast(`${v}.${saved.root} is now this artifact's address`);
    } catch (err) {
      const code = err instanceof ApiError ? err.status : 0;
      toast(
        code === 409
          ? `“${v}” is already taken`
          : code === 400
            ? "That name isn’t allowed"
            : "Could not claim name",
      );
    } finally {
      setBusy(false);
    }
  };
  return (
    <section className={s.group}>
      <h3 className={s.label}>Site address</h3>
      <div className={s.site}>
        <span className={s.siteUrl}>
          <span className="mono">{host}</span>
        </span>
        <Button size="sm" icon={<Icon name="copy" size={13} />} onClick={copy}>
          Copy
        </Button>
      </div>
      <form
        className={s.row}
        onSubmit={(e) => {
          e.preventDefault();
          if (label.state === "ok") claim();
        }}
      >
        <div className={s.affixWrap}>
          <label htmlFor="share-label" className="sr-only">
            Custom name
          </label>
          <input
            id="share-label"
            className={s.affixInput}
            value={labelDraft}
            maxLength={63}
            spellCheck={false}
            autoComplete="off"
            placeholder={saved.label ? saved.label : "custom-name"}
            onChange={(e) => setLabelDraft(e.target.value.toLowerCase())}
          />
          <span className={s.affix}>.{saved.root}</span>
        </div>
        <Button type="submit" disabled={label.state !== "ok" || busy}>
          {saved.label ? "Rename" : "Claim"}
        </Button>
      </form>
      <p className={label.state === "bad" ? s.hintBad : s.hint}>
        {label.state === "idle"
          ? `Also always at ${saved.slug}.${saved.root}. Claim a memorable name if you like.`
          : label.msg}
      </p>
    </section>
  );
}
