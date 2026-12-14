"use client";

import { useRouter } from "next/navigation";
import { useState, type FormEvent } from "react";

import { AuthCard, Field, FormError, SubmitButton } from "@/components/form";
import { Alert, Button, TextLink } from "@/components/ui";
import { ResendVerification, WhatsAppCodeForm } from "@/components/verification";
import { ApiError, authApi, type UnverifiedDetails } from "@/lib/api";

export default function LoginPage() {
  const router = useRouter();
  const [error, setError] = useState<string | null>(null);
  const [pending, setPending] = useState(false);
  // An account that still needs its email or WhatsApp number confirmed.
  const [unverified, setUnverified] = useState<UnverifiedDetails | null>(null);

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
      if (err instanceof ApiError && err.code === "account_not_verified")
        setUnverified((err.details as UnverifiedDetails | null) ?? { email, whatsapp: null, whatsapp_enabled: false });
      else setError(err instanceof ApiError ? err.message : "Could not reach the server");
      setPending(false);
    }
  }

  return (
    <AuthCard title="Log in" description="Welcome back. Log in to manage your orders.">
      {/* Outside the form: the WhatsApp code panel has a form of its own. */}
      {unverified && <VerifyPanel key={unverified.email} account={unverified} />}
      <form onSubmit={onSubmit}>
        <FormError message={error} />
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

/** Shown when the password was right but the account is not verified yet. */
function VerifyPanel({ account }: { account: UnverifiedDetails }) {
  const [codeSent, setCodeSent] = useState(false);
  const [sending, setSending] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const whatsapp = account.whatsapp_enabled ? account.whatsapp : null;

  async function sendCode() {
    setSending(true);
    setError(null);
    try {
      await authApi.sendWhatsAppCode(account.email);
      setCodeSent(true);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Could not reach the server");
    } finally {
      setSending(false);
    }
  }

  if (codeSent && whatsapp) {
    return (
      <div className="mb-6 rounded-xl border border-line p-4">
        <p className="mb-3 text-sm font-semibold">Verify by WhatsApp</p>
        <WhatsAppCodeForm email={account.email} phone={whatsapp} />
      </div>
    );
  }

  return (
    <Alert tone="warning" title="Confirm your account first" className="mb-5">
      <p className="mb-3">
        Open the link we sent to <span className="font-semibold break-all">{account.email}</span>
        {whatsapp && <>, or get a code on WhatsApp at {whatsapp}</>}. Then you can log in.
      </p>
      <div className="flex flex-wrap items-start gap-2">
        <ResendVerification email={account.email} />
        {whatsapp && (
          <Button type="button" variant="secondary" size="sm" loading={sending} onClick={sendCode}>
            Send WhatsApp code
          </Button>
        )}
      </div>
      {error && <p className="mt-2 text-xs font-medium">{error}</p>}
    </Alert>
  );
}
