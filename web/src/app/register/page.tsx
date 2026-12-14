"use client";

import { useState, type FormEvent } from "react";

import { AuthCard, Field, FormError, SubmitButton } from "@/components/form";
import { InboxIcon } from "@/components/icons";
import { ResendVerification } from "@/components/resend-verification";
import { TextLink } from "@/components/ui";
import { ApiError, authApi } from "@/lib/api";

export default function RegisterPage() {
  const [error, setError] = useState<string | null>(null);
  const [pending, setPending] = useState(false);
  // Set once registered: the account works after the emailed link is opened.
  const [sentTo, setSentTo] = useState<string | null>(null);

  async function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const form = new FormData(e.currentTarget);
    const email = String(form.get("email")).trim();
    setPending(true);
    setError(null);
    try {
      const { user } = await authApi.register({
        email,
        password: String(form.get("password")),
        name: String(form.get("name")),
        role: form.get("role") === "seller" ? "seller" : "buyer",
      });
      setSentTo(user.email);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Could not reach the server");
    } finally {
      setPending(false);
    }
  }

  if (sentTo) {
    return (
      <AuthCard title="Check your email" description="Your account is created. Confirm your address to start.">
        <div className="flex gap-4">
          <div className="grid size-11 shrink-0 place-items-center rounded-full bg-brand-soft text-brand-text">
            <InboxIcon size={20} />
          </div>
          <p className="text-sm leading-relaxed text-muted">
            We sent a confirmation link to <span className="font-semibold break-all text-fg">{sentTo}</span>. Open it to
            activate your account. The link expires in 24 hours.
          </p>
        </div>
        <div className="mt-6 rounded-xl bg-subtle p-4">
          <p className="mb-3 text-xs leading-relaxed text-muted">
            Nothing yet? It can take a minute; check your spam folder too.
          </p>
          <ResendVerification email={sentTo} sentAlready />
        </div>
        <p className="mt-6 text-center text-sm text-muted">
          Confirmed already? <TextLink href="/login">Log in</TextLink>
        </p>
      </AuthCard>
    );
  }

  return (
    <AuthCard title="Create an account" description="Buy services safely, or sell your own.">
      <form onSubmit={onSubmit}>
        <FormError message={error} />
        <Field label="Name" name="name" autoComplete="name" minLength={2} maxLength={100} required />
        <Field label="Email" name="email" type="email" autoComplete="email" required />
        <Field
          label="Password"
          hint="At least 8 characters."
          name="password"
          type="password"
          autoComplete="new-password"
          minLength={8}
          maxLength={72}
          required
        />
        <fieldset className="mb-6">
          <legend className="mb-1.5 text-sm font-medium">I want to</legend>
          <div className="grid grid-cols-2 gap-3">
            {[
              { value: "buyer", title: "Buy services", text: "Hire and pay safely" },
              { value: "seller", title: "Sell services", text: "Offer work, get paid" },
            ].map((r) => (
              <label
                key={r.value}
                className="cursor-pointer rounded-xl border border-line-strong p-3 transition-colors has-checked:border-brand has-checked:bg-brand-soft has-focus-visible:ring-4 has-focus-visible:ring-ring"
              >
                <input
                  type="radio"
                  name="role"
                  value={r.value}
                  defaultChecked={r.value === "buyer"}
                  className="sr-only"
                />
                <span className="block text-sm font-semibold">{r.title}</span>
                <span className="block text-xs text-muted">{r.text}</span>
              </label>
            ))}
          </div>
        </fieldset>
        <SubmitButton pending={pending}>Register</SubmitButton>
      </form>
      <p className="mt-6 text-center text-sm text-muted">
        Already have an account? <TextLink href="/login">Log in</TextLink>
      </p>
    </AuthCard>
  );
}
