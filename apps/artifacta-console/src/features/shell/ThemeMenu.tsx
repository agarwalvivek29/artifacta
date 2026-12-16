import { useState } from "react";
import { Icon, type IconName } from "../../components/Icon";
import { applyTheme, readTheme, type ThemePref } from "../../theme/theme";
import s from "./Header.module.css";

const OPTS: { v: ThemePref; label: string; icon: IconName }[] = [
  { v: "system", label: "System", icon: "monitor" },
  { v: "light", label: "Light", icon: "sun" },
  { v: "dark", label: "Dark", icon: "moon" },
];

export function ThemeMenu() {
  const [pref, setPref] = useState<ThemePref>(readTheme);
  return (
    <div role="radiogroup" aria-label="Theme" className={s.themeSeg}>
      {OPTS.map((o) => (
        <button
          key={o.v}
          type="button"
          role="radio"
          aria-checked={pref === o.v}
          title={o.label}
          aria-label={o.label}
          onClick={() => {
            applyTheme(o.v);
            setPref(o.v);
          }}
        >
          <Icon name={o.icon} size={15} />
        </button>
      ))}
    </div>
  );
}
