"use client";

import { useRouter } from "next/navigation";
import { useState, type FormEvent } from "react";

import { AuthCard, Field, FormError, SubmitButton } from "@/components/form";
import { TextLink } from "@/components/ui";
import { ApiError, authApi } from "@/lib/api";

export default function RegisterPage() {
  const router = useRouter();
  const [error, setError] = useState<string | null>(null);
  const [pending, setPending] = useState(false);

  async function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const form = new FormData(e.currentTarget);
    const email = String(form.get("email"));
    const password = String(form.get("password"));
    setPending(true);
    setError(null);
    try {
      await authApi.register({
        email,
        password,
        name: String(form.get("name")),
        role: form.get("role") === "seller" ? "seller" : "buyer",
      });
      await authApi.login({ email, password });
      router.push("/dashboard");
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Could not reach the server");
      setPending(false);
    }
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
