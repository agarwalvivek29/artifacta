import s from "./Chip.module.css";

export type Vis = "private" | "invited" | "org" | "link";
const LABEL: Record<Vis, string> = {
  private: "Private",
  invited: "Invited",
  org: "Org",
  link: "Anyone with link",
};

/** Access chip. Unknown values render as Private (fail closed in the UI too). */
export function VisChip({ vis, orgName }: { vis: string; orgName?: string }) {
  const v: Vis = vis in LABEL ? (vis as Vis) : "private";
  const text = v === "org" && orgName ? orgName : LABEL[v];
  return (
    <span className={`${s.chip} ${s[v]}`}>
      <span aria-hidden="true" className={s.dot} />
      {text}
    </span>
  );
}

export function Tag({ children }: { children: string }) {
  return <span className={s.tag}>{children}</span>;
}
