import { useRef, useState } from "react";
import { enc } from "../../api/client";
import { Button } from "../../components/Button";
import { Dialog } from "../../components/Dialog";
import { Icon } from "../../components/Icon";
import s from "./UploadDialog.module.css";

const ACCEPT =
  ".html,.htm,.pdf,.png,.jpg,.jpeg,.gif,.webp,.svg,text/html,application/pdf,image/png,image/jpeg,image/gif,image/webp,image/svg+xml";

/**
 * Upload a new artifact, or a new version of one (ADR-0024). Submits as a
 * native multipart form exactly like the legacy UI (POST /artifacts or
 * /artifacts/{slug}/versions → 303 redirect to the viewer), so the server's
 * same-origin check and limits apply unchanged.
 */
export function UploadDialog({
  open,
  onClose,
  version,
}: {
  open: boolean;
  onClose: () => void;
  version?: { slug: string; title: string };
}) {
  const fileRef = useRef<HTMLInputElement>(null);
  const [name, setName] = useState("");
  const [busy, setBusy] = useState(false);
  const isVersion = !!version;
  const action = isVersion
    ? `/artifacts/${enc(version!.slug)}/versions`
    : "/artifacts";

  const close = () => {
    setName("");
    setBusy(false);
    onClose();
  };

  return (
    <Dialog
      open={open}
      onClose={close}
      eyebrow={isVersion ? "New version" : "Upload"}
      title={isVersion ? "Upload a new version" : "Upload an artifact"}
    >
      <form
        method="POST"
        action={action}
        encType="multipart/form-data"
        className={s.form}
        onSubmit={() => setBusy(true)}
      >
        <input
          ref={fileRef}
          type="file"
          name="file"
          accept={ACCEPT}
          required
          hidden
          onChange={(e) => setName(e.target.files?.[0]?.name ?? "")}
        />
        <button
          type="button"
          className={`${s.pick} ${name ? s.has : ""}`}
          onClick={() => fileRef.current?.click()}
        >
          <Icon name="upload" size={18} />
          <span className={s.fname}>{name || "Choose a file…"}</span>
        </button>
        {isVersion ? (
          <p className={s.note}>
            Appends a new version to “{version!.title}”. Sharing and visibility
            stay the same.
          </p>
        ) : (
          <>
            <label className="sr-only" htmlFor="up-title">
              Title
            </label>
            <input
              id="up-title"
              className={s.input}
              name="title"
              placeholder="Title (optional)"
              maxLength={200}
              autoComplete="off"
            />
            <label className="sr-only" htmlFor="up-desc">
              Description
            </label>
            <input
              id="up-desc"
              className={s.input}
              name="description"
              placeholder="Description (optional), searchable"
              maxLength={500}
              autoComplete="off"
            />
          </>
        )}
        <div className={s.foot}>
          <span>
            {isVersion
              ? "Immutable new version · up to 25 MiB"
              : "HTML, PDF, or an image · up to 25 MiB · private by default"}
          </span>
          <Button variant="primary" type="submit" disabled={!name || busy}>
            {busy ? "Uploading…" : isVersion ? "Upload version" : "Upload"}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}
