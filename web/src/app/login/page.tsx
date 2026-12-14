"use client";

import { useRouter } from "next/navigation";
import { useState, type FormEvent } from "react";

import { AuthCard, Field, FormError, SubmitButton } from "@/components/form";
import { ResendVerification } from "@/components/resend-verification";
import { Alert, TextLink } from "@/components/ui";
import { ApiError, authApi } from "@/lib/api";

export default function LoginPage() {
  const router = useRouter();
  const [error, setError] = useState<string | null>(null);
  const [pending, setPending] = useState(false);
  // The address of an account that still needs its email confirmed.
  const [unverified, setUnverified] = useState<string | null>(null);

  async function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const form = new FormData(e.currentTarget);
    const email = String(form.get("email")).trim();
    setPending(true);
    setError(null);
    setUnverified(null);
    try {
      await authApi.login({ email, password: String(form.get("password")) });
      router.push("/dashboard");
    } catch (err) {
      if (err instanceof ApiError && err.code === "email_not_verified") setUnverified(email);
      else setError(err instanceof ApiError ? err.message : "Could not reach the server");
      setPending(false);
    }
  }

  return (
    <AuthCard title="Log in" description="Welcome back. Log in to manage your orders.">
      <form onSubmit={onSubmit}>
        <FormError message={error} />
        {unverified && (
          <Alert tone="warning" title="Confirm your email first" className="mb-5">
            <p className="mb-3">
              Open the link we sent to <span className="font-semibold break-all">{unverified}</span>, then log in.
            </p>
            <ResendVerification key={unverified} email={unverified} />
          </Alert>
        )}
        <Field label="Email" name="email" type="email" autoComplete="email" required />
        <Field label="Password" name="password" type="password" autoComplete="current-password" required />
        <SubmitButton pending={pending}>Log in</SubmitButton>
      </form>
      <div className="mt-6 rounded-xl bg-subtle p-4 text-xs leading-relaxed text-muted">
        <p className="mb-1 font-semibold text-fg">Trying the demo?</p>
        Log in as <code className="font-mono">demo.buyer@example.com</code>,{" "}
        <code className="font-mono">demo.seller@example.com</code> or{" "}
        <code className="font-mono">demo.admin@example.com</code> with password{" "}
        <code className="font-mono">demo-password-123</code>.
      </div>
      <p className="mt-6 text-center text-sm text-muted">
        No account yet? <TextLink href="/register">Register</TextLink>
      </p>
    </AuthCard>
  );
}
