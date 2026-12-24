import type { InputHTMLAttributes, ReactNode } from "react";

import { CheckIcon, ShieldIcon } from "./icons";
import { PasswordInput } from "./password-input";
import { Alert, Button, cn } from "./ui";

const AUTH_POINTS = [
  "Payments held in escrow until you accept the work",
  "Real-time chat with the seller inside every order",
  "Sellers withdraw to any Indonesian bank or e-wallet",
];

export function AuthCard({
  title,
  description,
  children,
}: {
  title: string;
  description?: string;
  children: ReactNode;
}) {
  return (
    <main className="relative flex flex-1 items-center justify-center overflow-hidden px-4 py-12 sm:py-16">
      <div aria-hidden className="bg-glow absolute inset-0 -z-10" />
      <div aria-hidden className="bg-grid absolute inset-0 -z-10" />
      <div className="grid w-full max-w-5xl overflow-hidden rounded-3xl border border-line bg-surface shadow-2xl shadow-indigo-950/15 lg:grid-cols-2">
        <aside className="relative hidden overflow-hidden bg-gradient-to-br from-indigo-600 via-violet-600 to-fuchsia-600 p-10 text-white lg:flex lg:flex-col">
          <div aria-hidden className="bg-stripes absolute inset-0 opacity-60" />
          <div aria-hidden className="absolute -right-20 -bottom-20 size-72 rounded-full bg-white/15 blur-3xl" />
          <div className="relative flex items-center gap-2.5 font-bold">
            <span className="grid size-9 place-items-center rounded-xl bg-white/20 ring-1 ring-white/30">
              <ShieldIcon size={17} />
            </span>
            Escrow Marketplace
          </div>
          <div className="relative mt-auto">
            <p className="text-3xl leading-tight font-extrabold tracking-tight text-balance">
              No delivery, no payout. Every order is protected.
            </p>
            <ul className="mt-6 space-y-3 text-sm text-white/90">
              {AUTH_POINTS.map((p) => (
                <li key={p} className="flex items-start gap-2.5">
                  <span className="mt-0.5 grid size-5 shrink-0 place-items-center rounded-full bg-white/25">
                    <CheckIcon size={12} />
                  </span>
                  {p}
                </li>
              ))}
            </ul>
          </div>
        </aside>
        <div className="p-6 sm:p-10">
          <h1 className="text-2xl font-extrabold tracking-tight">{title}</h1>
          {description && <p className="mt-1.5 text-sm text-muted">{description}</p>}
          <div className="mt-7">{children}</div>
        </div>
      </div>
    </main>
  );
}

const control =
  "w-full rounded-lg border border-line-strong bg-surface text-sm text-fg shadow-xs transition-colors " +
  "placeholder:text-faint focus:border-brand focus:ring-4 focus:ring-ring focus:outline-none " +
  "aria-invalid:border-red-400 disabled:opacity-60";

export const inputClass = cn(control, "h-10 px-3");
export const textareaClass = cn(control, "px-3 py-2 leading-relaxed");
const selectBase = cn(control, "ui-select open:border-brand open:ring-4 open:ring-ring");
export const selectClass = cn(selectBase, "h-10 pl-3");
/** A compact select for filters. */
export const filterSelectClass = cn(selectBase, "h-9 w-auto pl-3");

/** A labelled control with an optional hint and error. */
export function FormField({
  label,
  hint,
  error,
  children,
  className,
}: {
  label: ReactNode;
  hint?: ReactNode;
  error?: string;
  children: ReactNode;
  className?: string;
}) {
  return (
    <label className={cn("mb-4 block", className)}>
      <span className="mb-1.5 flex items-baseline justify-between gap-2 text-sm font-medium">{label}</span>
      {children}
      {hint && !error && <span className="mt-1.5 block text-xs text-muted">{hint}</span>}
      <FieldError message={error} />
    </label>
  );
}

export function Field({
  label,
  hint,
  error,
  ...props
}: { label: string; hint?: ReactNode; error?: string } & InputHTMLAttributes<HTMLInputElement>) {
  return (
    <FormField label={label} hint={hint} error={error}>
      {props.type === "password" ? (
        <PasswordInput {...props} aria-invalid={error ? true : undefined} className={inputClass} />
      ) : (
        <input {...props} aria-invalid={error ? true : undefined} className={inputClass} />
      )}
    </FormField>
  );
}

export function FieldError({ message }: { message?: string }) {
  if (!message) return null;
  return <span className="mt-1.5 block text-xs font-medium text-red-600 dark:text-red-400">{message}</span>;
}

export function SubmitButton({ pending, children }: { pending: boolean; children: ReactNode }) {
  return (
    <Button type="submit" loading={pending} block size="lg">
      {pending ? "Please wait…" : children}
    </Button>
  );
}

export function FormError({ message }: { message: string | null }) {
  if (!message) return null;
  return (
    <Alert tone="danger" className="mb-4">
      {message}
    </Alert>
  );
}
