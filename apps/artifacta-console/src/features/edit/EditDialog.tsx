import { useEffect, useState } from "react";
import { editArtifact, getArtifact } from "../../api/artifacts";
import { Button } from "../../components/Button";
import { Dialog } from "../../components/Dialog";
import { useToast } from "../../components/Toast";
import s from "../upload/UploadDialog.module.css";

/** Owner-only: edit title and description. Versioned bytes are untouched. */
export function EditDialog({
  slug,
  open,
  onClose,
  onSaved,
}: {
  slug: string;
  open: boolean;
  onClose: () => void;
  onSaved: (title: string) => void;
}) {
  const toast = useToast();
  const [title, setTitle] = useState("");
  const [desc, setDesc] = useState("");
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (!open) return;
    setErr("");
    getArtifact(slug)
      .then((m) => {
        setTitle(m.title || "");
        setDesc(m.description || "");
      })
      .catch(() => {
        toast("Could not load this artifact");
        onClose();
      });
  }, [open, slug, toast, onClose]);

  const save = async () => {
    const t = title.trim();
    if (!t) {
      setErr("Title can’t be empty.");
      return;
    }
    setBusy(true);
    try {
      await editArtifact(slug, t, desc.trim());
      onSaved(t);
      toast("Saved");
      onClose();
    } catch {
      setErr("Couldn’t save. Try again.");
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog
      open={open}
      onClose={onClose}
      eyebrow="Edit"
      title="Title & description"
      footer={
        <>
          <span style={{ color: "var(--danger)" }}>{err}</span>
          <Button variant="primary" onClick={save} disabled={busy}>
            Save
          </Button>
        </>
      }
    >
      <label
        htmlFor="ed-title"
        style={{ fontSize: 12.5, fontWeight: 600, color: "var(--ink-2)" }}
      >
        Title
      </label>
      <input
        id="ed-title"
        className={s.input}
        value={title}
        maxLength={200}
        onChange={(e) => setTitle(e.target.value)}
      />
      <label
        htmlFor="ed-desc"
        style={{ fontSize: 12.5, fontWeight: 600, color: "var(--ink-2)" }}
      >
        Description
      </label>
      <textarea
        id="ed-desc"
        className={s.input}
        style={{ height: 96, padding: 10, resize: "vertical" }}
        value={desc}
        maxLength={500}
        onChange={(e) => setDesc(e.target.value)}
      />
    </Dialog>
  );
}
