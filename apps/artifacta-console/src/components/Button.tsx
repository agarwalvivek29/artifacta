import type { ButtonHTMLAttributes, ReactNode } from "react";
import { forwardRef } from "react";
import s from "./Button.module.css";

type Variant = "primary" | "secondary" | "ghost" | "accent" | "danger";

export const Button = forwardRef<
  HTMLButtonElement,
  ButtonHTMLAttributes<HTMLButtonElement> & {
    variant?: Variant;
    size?: "sm" | "md" | "lg";
    icon?: ReactNode;
  }
>(function Button(
  {
    variant = "secondary",
    size = "md",
    icon,
    className,
    children,
    type = "button",
    ...rest
  },
  ref,
) {
  return (
    <button
      ref={ref}
      type={type}
      className={[s.btn, s[variant], s[size], className]
        .filter(Boolean)
        .join(" ")}
      {...rest}
    >
      {icon}
      {children}
    </button>
  );
});

export function IconButton({
  label,
  children,
  className,
  ...rest
}: ButtonHTMLAttributes<HTMLButtonElement> & { label: string }) {
  return (
    <button
      type="button"
      aria-label={label}
      title={label}
      className={[s.iconBtn, className].filter(Boolean).join(" ")}
      {...rest}
    >
      {children}
    </button>
  );
}
