import type { InputHTMLAttributes, ReactNode } from "react";

import { Alert, Button, Card, cn } from "./ui";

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
    <main className="flex flex-1 items-center justify-center px-4 py-12 sm:py-20">
      <div className="w-full max-w-md">
        <Card className="p-6 sm:p-8">
          <h1 className="text-xl font-bold tracking-tight">{title}</h1>
          {description && <p className="mt-1 text-sm text-muted">{description}</p>}
          <div className="mt-6">{children}</div>
        </Card>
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
      <input {...props} aria-invalid={error ? true : undefined} className={inputClass} />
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
