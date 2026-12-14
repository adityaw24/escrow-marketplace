"use client";

import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";

import { Alert, Button, ButtonLink } from "@/components/ui";
import { ApiError, authApi } from "@/lib/api";

const REDIRECT_AFTER_MS = 1_500;

type Phase =
  | { kind: "ready" }
  | { kind: "confirming" }
  | { kind: "done"; name: string }
  | { kind: "invalid" }
  | { kind: "error"; message: string };

/**
 * Confirms only on a click, not on page load: mail scanners that open links
 * would otherwise use up the one-time token before the user does.
 */
export function VerifyView({ token }: { token: string }) {
  const router = useRouter();
  const [phase, setPhase] = useState<Phase>(token ? { kind: "ready" } : { kind: "invalid" });

  useEffect(() => {
    if (phase.kind !== "done") return;
    const timer = setTimeout(() => router.replace("/dashboard"), REDIRECT_AFTER_MS);
    return () => clearTimeout(timer);
  }, [phase.kind, router]);

  async function confirm() {
    setPhase({ kind: "confirming" });
    try {
      const { user } = await authApi.verifyEmail(token);
      setPhase({ kind: "done", name: user.name });
    } catch (err) {
      if (err instanceof ApiError && (err.code === "invalid_token" || err.status === 400))
        return setPhase({ kind: "invalid" });
      setPhase({
        kind: "error",
        message: err instanceof ApiError ? err.message : "Could not reach the server",
      });
    }
  }

  switch (phase.kind) {
    case "done":
      return (
        <Alert tone="success" title={`Email confirmed. Welcome, ${phase.name}!`}>
          <p>You are logged in. Taking you to your dashboard…</p>
        </Alert>
      );
    case "invalid":
      return (
        <div className="space-y-4">
          <Alert tone="danger" title="This link does not work">
            <p>
              It may be incomplete, expired, or already used. If you confirmed before, just log in. Otherwise, log in
              with your email and password to get a new link.
            </p>
          </Alert>
          <ButtonLink href="/login" block>
            Go to login
          </ButtonLink>
        </div>
      );
    default:
      return (
        <div className="space-y-4">
          {phase.kind === "error" && <Alert tone="danger">{phase.message}</Alert>}
          <p className="text-sm text-muted">Confirm this email address to activate your account and log in.</p>
          <Button block size="lg" loading={phase.kind === "confirming"} onClick={confirm}>
            Confirm my email
          </Button>
        </div>
      );
  }
}
