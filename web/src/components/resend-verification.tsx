"use client";

import { useEffect, useState } from "react";

import { ApiError, authApi } from "@/lib/api";

import { Button } from "./ui";

/** The API sends at most one link a minute per account. */
const COOLDOWN_SECONDS = 60;

/** Asks the API to email a new verification link to `email`. */
export function ResendVerification({ email, sentAlready = false }: { email: string; sentAlready?: boolean }) {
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
      await authApi.resendVerification(email);
      setMessage("If the account still needs confirming, a new link is on its way. Check your spam folder too.");
      setWait(COOLDOWN_SECONDS);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Could not reach the server");
    } finally {
      setPending(false);
    }
  }

  return (
    <div className="space-y-2">
      <Button type="button" variant="secondary" size="sm" loading={pending} disabled={counting} onClick={resend}>
        {counting ? `Resend link in ${wait}s` : "Resend confirmation link"}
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
