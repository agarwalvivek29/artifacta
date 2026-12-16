import { useEffect, useState } from "react";
import {
  addGrant,
  getArtifact,
  removeGrant,
  setLabel,
  setVisibility,
} from "../../api/artifacts";
import { ApiError } from "../../api/client";
import { Avatar } from "../../components/Avatar";
import { Button } from "../../components/Button";
import { Dialog } from "../../components/Dialog";
import { useToast } from "../../components/Toast";
import {
  checkLabel,
  normalizeVis,
  validEmail,
  VIS,
  VIS_COPY,
  type Visibility,
} from "./rules";
import s from "./ShareDialog.module.css";

type Person = { id: string; email: string };
type State = {
  slug: string;
  title: string;
  root: string;
  vis: Visibility;
  label: string;
  owner: string;
  people: Person[];
};

/** The one Share dialog, used by both the dashboard and the viewer (spec 46). */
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
  const [st, setSt] = useState<State | null>(null);
  const [email, setEmail] = useState("");
  const [emailErr, setEmailErr] = useState("");
  const [labelDraft, setLabelDraft] = useState("");

  useEffect(() => {
    if (!open || !slug) return;
    let alive = true;
    setSt(null);
    getArtifact(slug)
      .then((m) => {
        if (!alive) return;
        const next: State = {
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
        setSt(next);
        setLabelDraft(next.label);
      })
      .catch(() => {
        toast("Could not load sharing settings");
        onClose();
      });
    return () => {
      alive = false;
    };
  }, [open, slug, toast, onClose]);

  const changeVis = async (v: Visibility) => {
    if (!st || v === st.vis) return;
    const prev = st.vis;
    setSt({ ...st, vis: v });
    try {
      await setVisibility(st.slug, v);
      toast(`Visibility set to ${VIS_COPY[v].label}`);
      onChanged?.();
    } catch {
      setSt((cur) => (cur ? { ...cur, vis: prev } : cur));
      toast("Could not change visibility");
    }
  };

  const invite = async () => {
    if (!st) return;
    const e = email.trim().toLowerCase();
    if (!validEmail(e)) {
      setEmailErr("Enter a valid email address.");
      return;
    }
    if (
      e === st.owner.toLowerCase() ||
      st.people.some((p) => p.email.toLowerCase() === e)
    ) {
      toast(`${e} already has access`);
      setEmail("");
      return;
    }
    try {
      await addGrant(st.slug, e);
      setSt({ ...st, people: [...st.people, { id: e, email: e }] });
      setEmail("");
      setEmailErr("");
      toast(`Invited ${e}`);
    } catch {
      toast(`Could not invite ${e}`);
    }
  };

  const remove = async (p: Person) => {
    if (!st) return;
    try {
      await removeGrant(st.slug, p.id);
      setSt({ ...st, people: st.people.filter((x) => x.id !== p.id) });
      toast(`Removed ${p.email}`);
    } catch {
      toast(`Could not remove ${p.email}`);
    }
  };

  const label = st ? checkLabel(labelDraft, st.label) : null;
  const claim = async () => {
    if (!st) return;
    const v = labelDraft.trim().toLowerCase();
    try {
      await setLabel(st.slug, v);
      setSt({ ...st, label: v });
      toast(`Claimed ${v}.${st.root}`);
    } catch (err) {
      const code = err instanceof ApiError ? err.status : 0;
      toast(
        code === 409
          ? `“${v}” is already taken`
          : code === 400
            ? "That name isn’t allowed"
            : "Could not claim name",
      );
    }
  };

  const copyAuto = () => {
    if (!st) return;
    const u = `https://${st.slug}.${st.root}`;
    navigator.clipboard?.writeText(u).catch(() => {});
    toast(`Copied ${u}`);
  };

  return (
    <Dialog
      open={open}
      onClose={onClose}
      eyebrow="Share"
      title={st?.title ?? "Loading…"}
      footer={
        <>
          <span>Changes save instantly</span>
          <Button variant="primary" onClick={onClose}>
            Done
          </Button>
        </>
      }
    >
      {st && (
        <>
          <section className={s.group}>
            <div className={s.label}>Who can view</div>
            <div role="group" aria-label="Visibility" className={s.seg}>
              {VIS.map((v) => (
                <button
                  key={v}
                  type="button"
                  aria-pressed={st.vis === v}
                  className={s.segBtn}
                  onClick={() => changeVis(v)}
                >
                  {VIS_COPY[v].label}
                </button>
              ))}
            </div>
            <p className={s.desc}>
              <span className={`${s.dot} ${s[st.vis]}`} aria-hidden="true" />
              {VIS_COPY[st.vis].desc}
            </p>
          </section>

          {st.vis === "invited" && (
            <section className={s.group}>
              <label htmlFor="share-email" className={s.label}>
                Invite by email
              </label>
              <div className={s.row}>
                <input
                  id="share-email"
                  type="email"
                  className={s.input}
                  placeholder="name@company.com"
                  value={email}
                  autoComplete="off"
                  spellCheck={false}
                  onChange={(e) => {
                    setEmail(e.target.value);
                    setEmailErr("");
                  }}
                  onKeyDown={(e) => {
                    if (e.key === "Enter") {
                      e.preventDefault();
                      invite();
                    }
                  }}
                />
                <Button variant="primary" onClick={invite}>
                  Invite
                </Button>
              </div>
              <p className={emailErr ? s.hintBad : s.hint}>
                {emailErr ||
                  "They get access after signing in with their work account."}
              </p>
              <div className={s.subhead}>
                <span>People with access</span>
                <span className="mono">
                  {st.people.length + (st.owner ? 1 : 0)}
                </span>
              </div>
              <ul className={s.people}>
                {st.owner && (
                  <li>
                    <Avatar email={st.owner} />
                    <span className={s.email}>{st.owner}</span>
                    <span className={s.muted}>Owner</span>
                  </li>
                )}
                {st.people.map((p) => (
                  <li key={p.id}>
                    <Avatar email={p.email} />
                    <span className={s.email}>{p.email}</span>
                    <Button
                      variant="danger"
                      size="sm"
                      aria-label={`Remove ${p.email}`}
                      onClick={() => remove(p)}
                    >
                      Remove
                    </Button>
                  </li>
                ))}
              </ul>
            </section>
          )}

          {st.vis === "link" && st.root && label && (
            <section className={s.group}>
              <div className={s.label}>Address</div>
              <div className={s.addr}>
                <div className={s.addrRow}>
                  <div className={s.addrTop}>
                    <span>Automatic subdomain</span>
                    <span className={s.badgeOk}>always on</span>
                  </div>
                  <div className={s.url}>
                    <span className="mono">
                      {st.slug}
                      <span className={s.muted}>.{st.root}</span>
                    </span>
                    <Button
                      size="sm"
                      onClick={copyAuto}
                      aria-label="Copy automatic URL"
                    >
                      Copy
                    </Button>
                  </div>
                </div>
                <div className={s.addrRow}>
                  <label htmlFor="share-label" className={s.addrTop}>
                    <span>Custom name</span>
                    {label.state !== "idle" && (
                      <span
                        className={
                          label.state === "bad" ? s.badgeBad : s.badgeOk
                        }
                      >
                        {label.state === "bad"
                          ? "unavailable"
                          : label.state === "claimed"
                            ? "claimed ✓"
                            : "available"}
                      </span>
                    )}
                  </label>
                  <div className={s.affixWrap}>
                    <input
                      id="share-label"
                      className={s.affixInput}
                      value={labelDraft}
                      maxLength={63}
                      spellCheck={false}
                      autoComplete="off"
                      placeholder="my-page"
                      onChange={(e) =>
                        setLabelDraft(e.target.value.toLowerCase())
                      }
                    />
                    <span className={s.affix}>.{st.root}</span>
                  </div>
                  <p className={label.state === "bad" ? s.hintBad : s.hint}>
                    {label.msg}
                  </p>
                  <div>
                    <Button
                      size="sm"
                      disabled={label.state !== "ok"}
                      onClick={claim}
                    >
                      {label.state === "claimed" ? "Claimed" : "Claim name"}
                    </Button>
                  </div>
                </div>
              </div>
            </section>
          )}

          {(st.vis === "private" ||
            st.vis === "org" ||
            (st.vis === "link" && !st.root)) && (
            <p className={s.note}>
              {st.vis === "private"
                ? "Private artifacts have no shareable address. Switch to Invited, Org, or Link to give people a way in."
                : st.vis === "org"
                  ? "Everyone signed in to your organization can open this at its /a/ link."
                  : "Anyone on the VPN with the /a/ link can view, no login. Subdomain hosting is not enabled on this deployment."}
            </p>
          )}
        </>
      )}
    </Dialog>
  );
}
