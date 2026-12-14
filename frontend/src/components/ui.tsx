// SPDX-License-Identifier: Apache-2.0
// Small shared controls in the app's visual language.

import type { ButtonHTMLAttributes, InputHTMLAttributes, ReactNode, SelectHTMLAttributes } from "react";

export function cx(...parts: (string | false | null | undefined)[]): string {
  return parts.filter(Boolean).join(" ");
}

type Variant = "primary" | "secondary" | "ghost";

export function Button({
  variant = "secondary",
  className,
  children,
  ...rest
}: ButtonHTMLAttributes<HTMLButtonElement> & { variant?: Variant }) {
  return (
    <button
      type="button"
      className={cx(
        "inline-flex h-9 items-center justify-center gap-2 rounded-md px-4 text-sm font-semibold whitespace-nowrap transition-colors disabled:cursor-not-allowed disabled:opacity-50",
        variant === "primary" && "bg-accent text-accent-ink hover:bg-accent-hover",
        variant === "secondary" && "border border-line-strong bg-transparent text-text hover:border-accent",
        variant === "ghost" && "text-text hover:bg-raised",
        className,
      )}
      {...rest}
    >
      {children}
    </button>
  );
}

export function TextInput({ className, mono, ...rest }: InputHTMLAttributes<HTMLInputElement> & { mono?: boolean }) {
  return (
    <input
      className={cx(
        "h-9 w-full rounded-md border border-border bg-bg px-3 text-sm text-text placeholder:text-muted focus:border-accent focus:outline-none",
        mono && "font-mono",
        className,
      )}
      spellCheck={false}
      autoComplete="off"
      {...rest}
    />
  );
}

export function Select({ className, children, ...rest }: SelectHTMLAttributes<HTMLSelectElement>) {
  return (
    <select
      className={cx(
        "h-9 w-full rounded-md border border-border bg-bg px-3 text-sm text-text focus:border-accent focus:outline-none",
        className,
      )}
      {...rest}
    >
      {children}
    </select>
  );
}

export function Label({ htmlFor, children }: { htmlFor?: string; children: ReactNode }) {
  return (
    <label htmlFor={htmlFor} className="mb-1.5 block text-xs font-medium text-muted">
      {children}
    </label>
  );
}

export function Hint({ children }: { children: ReactNode }) {
  return <p className="mt-1.5 text-xs text-muted">{children}</p>;
}

export function SectionTitle({ children }: { children: ReactNode }) {
  return <h2 className="mb-3 font-heading text-base font-semibold text-text">{children}</h2>;
}

export function Checkbox({
  checked,
  onChange,
  children,
  id,
  disabled,
}: {
  checked: boolean;
  onChange: (v: boolean) => void;
  children: ReactNode;
  id: string;
  disabled?: boolean;
}) {
  return (
    <label
      htmlFor={id}
      className={cx("inline-flex items-center gap-2 text-sm text-text", disabled ? "opacity-50" : "cursor-pointer")}
    >
      <input
        id={id}
        type="checkbox"
        className="size-4 accent-[var(--color-accent)]"
        checked={checked}
        disabled={disabled}
        onChange={(e) => onChange(e.target.checked)}
      />
      {children}
    </label>
  );
}

/** A radio option shown as a card with a title and a description. */
export function OptionCard({
  name,
  checked,
  onSelect,
  title,
  description,
}: {
  name: string;
  checked: boolean;
  onSelect: () => void;
  title: string;
  description: ReactNode;
}) {
  return (
    <label
      className={cx(
        "flex cursor-pointer items-center gap-3 rounded-lg border px-4 py-3",
        checked ? "border-accent bg-accent-soft" : "border-border bg-bg hover:border-muted",
      )}
    >
      <input
        type="radio"
        name={name}
        checked={checked}
        onChange={onSelect}
        className="size-4 accent-[var(--color-accent)]"
      />
      <span className="min-w-0">
        <span className="block text-sm font-medium text-text">{title}</span>
        <span className="block truncate text-xs text-muted">{description}</span>
      </span>
    </label>
  );
}

/** Text that is data: shown as escaped text in a monospace block. */
export function Code({ children, className }: { children: string; className?: string }) {
  return (
    <pre
      data-selectable
      className={cx("font-mono text-xs leading-5 whitespace-pre-wrap break-all text-text", className)}
    >
      {children}
    </pre>
  );
}
