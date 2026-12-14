"use client";

import { useRouter } from "next/navigation";
import { useEffect, useState, type FormEvent } from "react";

import { ApiError, authApi } from "@/lib/api";

import { FieldError, inputClass } from "./form";
import { Button, cn } from "./ui";

/** The API sends at most one link or code a minute per account. */
const COOLDOWN_SECONDS = 60;

const errorText = (err: unknown) => (err instanceof ApiError ? err.message : "Could not reach the server");

/** A button that sends something again, then waits out the API's cooldown. */
export function ResendButton({
  label,
  sentMessage,
  send,
  sentAlready = false,
}: {
  label: string;
  sentMessage: string;
  send: () => Promise<unknown>;
  sentAlready?: boolean;
}) {
  const [pending, setPending] = useState(false);
  const [wait, setWait] = useState(sentAlready ? COOLDOWN_SECONDS : 0);
  const [message, setMessage] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const counting = wait > 0;
  useEffect(() => {
    if (!counting) return;
    const timer = setInterval(() => setWait((s) => Math.max(0, s - 1)), 1000);
    return () => clearInterval(timer);
  }, [counting]);

  async function resend() {
    setPending(true);
    setError(null);
    setMessage(null);
    try {
      await send();
      setMessage(sentMessage);
      setWait(COOLDOWN_SECONDS);
    } catch (err) {
      setError(errorText(err));
    } finally {
      setPending(false);
    }
  }

  return (
    <div className="space-y-2">
      <Button type="button" variant="secondary" size="sm" loading={pending} disabled={counting} onClick={resend}>
        {counting ? `${label} in ${wait}s` : label}
      </Button>
      {message && (
        <p className="text-xs text-muted" role="status">
          {message}
        </p>
      )}
      {error && (
        <p className="text-xs text-red-600 dark:text-red-400" role="alert">
          {error}
        </p>
      )}
    </div>
  );
}

/** Emails a new verification link to `email`. */
export function ResendVerification({ email, sentAlready = false }: { email: string; sentAlready?: boolean }) {
  return (
    <ResendButton
      label="Resend confirmation link"
      sentMessage="If the account still needs confirming, a new link is on its way. Check your spam folder too."
      send={() => authApi.resendVerification(email)}
      sentAlready={sentAlready}
    />
  );
}

/**
 * Takes the six-digit code sent over WhatsApp. A right code verifies the
 * account and logs in; each code allows five tries.
 */
export function WhatsAppCodeForm({
  email,
  phone,
  sentAlready = true,
}: {
  email: string;
  /** The number the code went to, masked or not, for display. */
  phone: string;
  sentAlready?: boolean;
}) {
  const router = useRouter();
  const [code, setCode] = useState("");
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setPending(true);
    setError(null);
    try {
      await authApi.verifyWhatsApp(email, code);
      router.push("/dashboard");
    } catch (err) {
      setError(errorText(err));
      setPending(false);
    }
  }

  return (
    <form onSubmit={onSubmit} className="space-y-4">
      <p className="text-sm leading-relaxed text-muted">
        Enter the 6-digit code we sent on WhatsApp to <span className="font-semibold text-fg">{phone}</span>. It expires
        in 10 minutes.
      </p>
      <label className="block">
        <span className="sr-only">Verification code</span>
        <input
          name="code"
          value={code}
          onChange={(e) => setCode(e.target.value.replace(/\D/g, "").slice(0, 6))}
          inputMode="numeric"
          autoComplete="one-time-code"
          pattern="[0-9]{6}"
          placeholder="000000"
          required
          aria-invalid={error ? true : undefined}
          className={cn(
            inputClass,
            "h-14 text-center font-mono text-2xl tracking-[0.5em] placeholder:tracking-[0.5em]",
          )}
        />
        <FieldError message={error ?? undefined} />
      </label>
      <Button type="submit" block size="lg" loading={pending} disabled={code.length !== 6}>
        Verify and log in
      </Button>
      <ResendButton
        label="Send a new code"
        sentMessage="If the account still needs confirming, a new code is on its way."
        send={() => authApi.sendWhatsAppCode(email)}
        sentAlready={sentAlready}
      />
    </form>
  );
}
