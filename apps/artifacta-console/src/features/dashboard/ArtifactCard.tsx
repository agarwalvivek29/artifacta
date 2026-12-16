import { Avatar } from "../../components/Avatar";
import { VisChip } from "../../components/Chip";
import { Icon } from "../../components/Icon";
import { canUploadVersion, kindLabel, relativeTime, type Row } from "./library";
import s from "./Dashboard.module.css";

export type RowActions = {
  onShare: (a: Row) => void;
  onCopy: (a: Row) => void;
  onNewVersion: (a: Row) => void;
  uploadEnabled: boolean;
  orgName?: string;
};

/** Links into the viewer are plain <a> (full navigation), never client-side
 * routing: the viewer page must load with the viewer CSP so the artifact's own
 * scripts run (spec 46, R1). */
export const viewerHref = (slug: string) => `/a/${encodeURIComponent(slug)}`;

export function ArtifactCard({
  a,
  onShare,
  onCopy,
  onNewVersion,
  uploadEnabled,
  orgName,
}: { a: Row } & RowActions) {
  return (
    <article className={s.card}>
      <a
        className={s.thumb}
        href={viewerHref(a.slug)}
        tabIndex={-1}
        aria-hidden="true"
      >
        <span className={s.sheet}>
          <Preview a={a} />
        </span>
      </a>
      <div className={s.acts}>
        {a.isOwner && (
          <button
            type="button"
            className={s.act}
            aria-label={`Share ${a.title}`}
            title="Share"
            onClick={() => onShare(a)}
          >
            <Icon name="share" size={14} />
          </button>
        )}
        {canUploadVersion(a, uploadEnabled) && (
          <button
            type="button"
            className={s.act}
            aria-label={`Upload a new version of ${a.title}`}
            title="Upload a new version"
            onClick={() => onNewVersion(a)}
          >
            <Icon name="upload" size={14} />
          </button>
        )}
        <button
          type="button"
          className={s.act}
          aria-label={`Copy link to ${a.title}`}
          title="Copy link"
          onClick={() => onCopy(a)}
        >
          <Icon name="link" size={14} />
        </button>
      </div>
      <div className={s.meta}>
        <div className={s.row1}>
          <a className={s.cardTitle} href={viewerHref(a.slug)}>
            {a.title || a.slug}
          </a>
          {a.latestVersion > 0 && (
            <span className={s.ver}>v{a.latestVersion}</span>
          )}
        </div>
        <div className={s.desc} title={a.description}>
          {a.description}
        </div>
        <div className={s.row3}>
          <VisChip vis={a.visibility} orgName={orgName} />
          <span className={s.byline}>
            {!a.isOwner && a.ownerEmail ? (
              <>
                <Avatar email={a.ownerEmail} size={18} />
                <span className={s.who} title={`Owned by ${a.ownerEmail}`}>
                  {a.ownerEmail}
                </span>
                <span aria-hidden="true">·</span>
              </>
            ) : null}
            <span>{relativeTime(a.createdAt)}</span>
          </span>
        </div>
      </div>
    </article>
  );
}

/** Card preview by kind: images as an image, PDFs as a document tile (a PDF
 * can't render in a sandboxed preview frame), everything else as a live,
 * sandboxed, non-interactive frame. ?preview=1 skips the VIEW audit row. */
function Preview({ a }: { a: Row }) {
  const raw = `/a/${encodeURIComponent(a.slug)}/raw?preview=1`;
  const kind = kindLabel(a.contentType);
  if (kind === "image" || kind === "svg")
    return <img src={raw} alt="" className={s.thumbImg} loading="lazy" />;
  if (kind === "pdf")
    return (
      <span className={s.docTile}>
        <Icon name="file" size={26} />
        <span>PDF</span>
      </span>
    );
  return (
    <iframe
      src={raw}
      sandbox="allow-scripts"
      loading="lazy"
      tabIndex={-1}
      title={`Preview of ${a.title}`}
      referrerPolicy="no-referrer"
    />
  );
}
