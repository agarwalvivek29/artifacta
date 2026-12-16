import { useEffect, useRef, type ReactNode } from "react";
import { Icon } from "./Icon";
import s from "./Dialog.module.css";

/**
 * Modal built on the native <dialog>: showModal() gives us focus trapping,
 * inert background and Esc-to-close for free. Clicking the backdrop closes.
 */
export function Dialog({
  open,
  onClose,
  eyebrow,
  title,
  children,
  footer,
  width = 480,
}: {
  open: boolean;
  onClose: () => void;
  eyebrow?: string;
  title: ReactNode;
  children: ReactNode;
  footer?: ReactNode;
  width?: number;
}) {
  const ref = useRef<HTMLDialogElement>(null);

  useEffect(() => {
    const d = ref.current;
    if (!d) return;
    if (open && !d.open) {
      if (typeof d.showModal === "function") d.showModal();
      else d.setAttribute("open", "");
    } else if (!open && d.open) {
      if (typeof d.close === "function") d.close();
      else d.removeAttribute("open");
    }
  }, [open]);

  return (
    <dialog
      ref={ref}
      className={s.dialog}
      style={{ width: `min(calc(100vw - 32px), ${width}px)` }}
      aria-labelledby="dlg-title"
      onCancel={(e) => {
        e.preventDefault();
        onClose();
      }}
      onClick={(e) => {
        if (e.target === ref.current) onClose();
      }}
    >
      {open && (
        <div className={s.panel}>
          <div className={s.head}>
            <div className={s.titles}>
              {eyebrow && <div className={s.eyebrow}>{eyebrow}</div>}
              <h2 id="dlg-title" className={s.title}>
                {title}
              </h2>
            </div>
            <button
              type="button"
              className={s.close}
              aria-label="Close"
              onClick={onClose}
            >
              <Icon name="close" size={16} />
            </button>
          </div>
          <div className={s.body}>{children}</div>
          {footer && <div className={s.foot}>{footer}</div>}
        </div>
      )}
    </dialog>
  );
}
