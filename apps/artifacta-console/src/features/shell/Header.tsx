import { useEffect, useRef, useState } from "react";
import { Link } from "react-router-dom";
import type { WireMe } from "../../api/wire";
import { useConfig } from "../../app/session";
import { Avatar } from "../../components/Avatar";
import { Button } from "../../components/Button";
import { Icon } from "../../components/Icon";
import { Mark } from "../../components/Mark";
import { ThemeMenu } from "./ThemeMenu";
import { rememberSignOut } from "../../app/signin";
import s from "./Header.module.css";

export function Brand() {
  const cfg = useConfig();
  const org = cfg.data?.orgName;
  return (
    <Link to="/" className={s.brand}>
      {cfg.data?.logoUrl ? (
        <img src={cfg.data.logoUrl} alt={org || "logo"} className={s.logo} />
      ) : (
        <Mark />
      )}
      <span className={s.org}>{org || "ArtifactA"}</span>
      {org && <span className={s.cobrand}>on ArtifactA</span>}
    </Link>
  );
}

export function AccountMenu({ me }: { me: WireMe }) {
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!open) return;
    const onDoc = (e: MouseEvent) => {
      if (!ref.current?.contains(e.target as Node)) setOpen(false);
    };
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && setOpen(false);
    document.addEventListener("mousedown", onDoc);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onDoc);
      document.removeEventListener("keydown", onKey);
    };
  }, [open]);
  return (
    <div className={s.account} ref={ref}>
      <button
        type="button"
        className={s.accountBtn}
        aria-haspopup="menu"
        aria-expanded={open}
        aria-label={`Account menu for ${me.email}`}
        onClick={() => setOpen(!open)}
      >
        <Avatar email={me.email} />
        <Icon name="chevron" size={14} />
      </button>
      {open && (
        <div role="menu" className={s.menu}>
          <div className={s.menuHead}>
            <div className={s.menuLbl}>Signed in as</div>
            <div className={s.menuEmail}>{me.email}</div>
          </div>
          <div className={s.menuRow}>
            <span>Theme</span>
            <ThemeMenu />
          </div>
          <a role="menuitem" href="/docs" className={s.menuItem}>
            <Icon name="book" size={15} />
            Docs
          </a>
          <a
            role="menuitem"
            href="/logout"
            className={s.menuItem}
            onClick={rememberSignOut}
          >
            <Icon name="signout" size={15} />
            Sign out
          </a>
        </div>
      )}
    </div>
  );
}

export function Header({
  me,
  onUpload,
}: {
  me: WireMe;
  onUpload?: () => void;
}) {
  return (
    <header className={s.header}>
      <Brand />
      <div className={s.right}>
        <Link className={s.docs} to="/docs">
          Docs
        </Link>
        {onUpload && (
          <Button
            variant="primary"
            icon={<Icon name="upload" />}
            onClick={onUpload}
          >
            Upload
          </Button>
        )}
        <AccountMenu me={me} />
      </div>
    </header>
  );
}
