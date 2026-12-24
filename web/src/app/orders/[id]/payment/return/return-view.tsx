"use client";

import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";

import { Check, Clock, Loader2, ShieldCheck, TriangleAlert } from "lucide-react";
import type { ReactNode } from "react";

import { Button, ButtonLink, cn } from "@/components/ui";
import { ApiError, paymentsApi, type Payment } from "@/lib/api";
import { formatDateTime, formatPaymentMethod, formatRupiah } from "@/lib/format";

const CHECK_EVERY_MS = 3_000; // the API asks Xendit at most this often per payment
const CHECKS = 10;
const REDIRECT_AFTER_MS = 2_500;

type Phase =
  | { kind: "checking" }
  | { kind: "paid"; payment: Payment }
  | { kind: "not_completed" } // Xendit's failure redirect, and the payment is still open
  | { kind: "closed"; payment: Payment } // expired, failed or needs a refund
  | { kind: "waiting" } // still pending after every check
  | { kind: "error"; message: string };

const sleep = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms));

/**
 * The page the buyer lands on after Xendit. The redirect itself proves
 * nothing, so the page asks the API, which checks the invoice with Xendit.
 * This makes the result show up at once even when the webhook is late or
 * lost; the webhook and the API's reconciler still settle it either way.
 */
export function ReturnView({ id, failed }: { id: string; failed: boolean }) {
  const router = useRouter();
  const [phase, setPhase] = useState<Phase>({ kind: "checking" });
  const [round, setRound] = useState(0);
  const orderHref = `/orders/${id}`;

  useEffect(() => {
    let cancelled = false;

    async function check() {
      const attempts = failed ? 1 : CHECKS;
      let lastError: unknown = null;
      for (let i = 0; i < attempts; i++) {
        if (i > 0) await sleep(CHECK_EVERY_MS);
        if (cancelled) return;
        try {
          const { payment } = await paymentsApi.refresh(id);
          if (cancelled) return;
          lastError = null;
          if (!payment)
            return setPhase({
              kind: "error",
              message: "This order has no payment yet.",
            });
          if (payment.status === "paid") return setPhase({ kind: "paid", payment });
          if (payment.status !== "pending") return setPhase({ kind: "closed", payment });
        } catch (err) {
          if (cancelled) return;
          if (err instanceof ApiError && err.status === 401) return router.replace("/login");
          if (err instanceof ApiError && err.status === 404)
            return setPhase({ kind: "error", message: "Order not found." });
          lastError = err;
        }
      }
      if (lastError)
        setPhase({
          kind: "error",
          message: "Could not reach the server to check your payment.",
        });
      else setPhase(failed ? { kind: "not_completed" } : { kind: "waiting" });
    }

    check();
    return () => {
      cancelled = true;
    };
  }, [id, failed, round, router]);

  useEffect(() => {
    if (phase.kind !== "paid") return;
    const timer = setTimeout(() => router.replace(orderHref), REDIRECT_AFTER_MS);
    return () => clearTimeout(timer);
  }, [phase.kind, orderHref, router]);

  function checkAgain() {
    setPhase({ kind: "checking" });
    setRound((r) => r + 1);
  }

  const backLink = (label: string, variant: "primary" | "secondary" = "secondary") => (
    <ButtonLink href={orderHref} variant={variant}>
      {label}
    </ButtonLink>
  );

  switch (phase.kind) {
    case "checking":
      return (
        <Panel title="Confirming your payment" tone="neutral">
          <p>Checking with Xendit. This usually takes a few seconds, so please keep this page open.</p>
          <ol className="mx-auto max-w-xs space-y-2.5 text-left">
            {[
              { label: "Back from the payment page", done: true },
              { label: "Checking with Xendit", done: false },
              { label: "Updating your order", done: false },
            ].map((s, i) => (
              <li key={s.label} className="flex items-center gap-3">
                <span
                  className={cn(
                    "grid size-6 shrink-0 place-items-center rounded-full",
                    s.done ? "bg-emerald-500 text-white" : i === 1 ? "bg-brand-soft text-brand-text" : "bg-subtle text-faint",
                  )}
                >
                  {s.done ? <Check size={13} strokeWidth={3} /> : i === 1 ? <Loader2 size={13} className="animate-spin" /> : <span className="size-1.5 rounded-full bg-current" />}
                </span>
                <span className={cn(s.done || i === 1 ? "text-fg" : "text-faint")}>{s.label}</span>
              </li>
            ))}
          </ol>
        </Panel>
      );
    case "paid":
      return (
        <Panel title="Payment confirmed" tone="success">
          <p>Your money is safe in escrow. The seller is paid only after you accept the work.</p>
          <dl className="divide-y divide-line rounded-2xl border border-line bg-subtle/50 text-left">
            <Row label="Amount" value={<span className="text-lg font-extrabold text-fg">{formatRupiah(phase.payment.amount)}</span>} />
            {phase.payment.payment_method && (
              <Row
                label="Paid with"
                value={<span className="font-semibold text-fg">{formatPaymentMethod(phase.payment.payment_method)}</span>}
              />
            )}
            {phase.payment.paid_at && <Row label="Paid at" value={<span className="text-fg">{formatDateTime(phase.payment.paid_at)}</span>} />}
            <Row
              label="Status"
              value={
                <span className="inline-flex items-center gap-1.5 font-semibold text-emerald-600 dark:text-emerald-400">
                  <ShieldCheck size={14} />
                  Held in escrow
                </span>
              }
            />
          </dl>
          <div>
            <p className="mb-2 text-xs text-faint">Taking you back to your order…</p>
            <div className="mx-auto mb-5 h-1 max-w-48 overflow-hidden rounded-full bg-subtle">
              <div className="countdown-bar h-full rounded-full bg-emerald-500" />
            </div>
            {backLink("Go to the order now", "primary")}
          </div>
        </Panel>
      );
    case "not_completed":
      return (
        <Panel title="Payment not completed" tone="warning">
          <p>
            The payment page was closed before the payment went through. No money was taken; you can pay again from the
            order.
          </p>
          <div>{backLink("Back to the order")}</div>
        </Panel>
      );
    case "closed":
      return (
        <Panel
          title={phase.payment.status === "refund_required" ? "Payment will be refunded" : "Payment not completed"}
          tone="warning"
        >
          <p>
            {phase.payment.status === "expired" &&
              "This payment page expired before it was paid. Start a new payment from the order."}
            {phase.payment.status === "failed" &&
              "This payment did not go through. Start a new payment from the order."}
            {phase.payment.status === "refund_required" &&
              "Your payment arrived after the order was cancelled, so it will be refunded."}
          </p>
          <div>{backLink("Back to the order")}</div>
        </Panel>
      );
    case "waiting":
      return (
        <Panel title="Waiting for confirmation" tone="waiting">
          <p>
            Xendit has not confirmed the payment yet. Some methods, such as bank transfers, take a few minutes. If you
            paid, the order updates on its own; you do not need to pay again.
          </p>
          <div className="flex flex-wrap justify-center gap-2">
            <Button onClick={checkAgain}>Check again</Button>
            {backLink("Back to the order")}
          </div>
        </Panel>
      );
    case "error":
      return (
        <Panel title="Could not check the payment" tone="warning">
          <p>{phase.message} If you paid, the order still updates once Xendit confirms it.</p>
          <div className="flex flex-wrap justify-center gap-2">
            <Button onClick={checkAgain}>Try again</Button>
            {backLink("Back to the order")}
          </div>
        </Panel>
      );
  }
}

const TONE: Record<"neutral" | "waiting" | "success" | "warning", { band: string; icon: ReactNode; halo: string }> = {
  neutral: {
    band: "from-indigo-500 via-violet-500 to-fuchsia-500",
    icon: <Loader2 size={30} className="animate-spin" />,
    halo: "animate-ping",
  },
  waiting: { band: "from-sky-500 via-blue-500 to-indigo-500", icon: <Clock size={30} />, halo: "" },
  success: { band: "from-emerald-500 via-teal-500 to-cyan-500", icon: <Check size={32} strokeWidth={3} />, halo: "" },
  warning: { band: "from-amber-400 via-orange-500 to-rose-500", icon: <TriangleAlert size={30} />, halo: "" },
};

function Row({ label, value }: { label: string; value: ReactNode }) {
  return (
    <div className="flex items-center justify-between gap-4 px-4 py-3 text-sm">
      <dt className="whitespace-nowrap text-muted">{label}</dt>
      <dd className="text-right">{value}</dd>
    </div>
  );
}

function Panel({ title, tone, children }: { title: string; tone: keyof typeof TONE; children: ReactNode }) {
  const t = TONE[tone];
  return (
    <section className="overflow-hidden rounded-3xl border border-line bg-surface text-center shadow-xl shadow-indigo-500/5">
      <div className={cn("relative h-28 bg-gradient-to-br", t.band)}>
        <div aria-hidden className="bg-stripes absolute inset-0 opacity-30" />
      </div>
      <div aria-live="polite" className="relative -mt-12 px-6 pb-8 sm:px-10 sm:pb-10">
        <span className="relative mx-auto grid size-24 place-items-center">
          {t.halo && <span aria-hidden className={cn("absolute inset-2 rounded-full bg-white/40", t.halo)} />}
          <span
            className={cn(
              "relative grid size-24 place-items-center rounded-full bg-gradient-to-br text-white shadow-xl ring-8 ring-surface",
              t.band,
            )}
          >
            {t.icon}
          </span>
        </span>
        <h1 className="mt-5 mb-2 text-2xl font-extrabold tracking-tight">{title}</h1>
        <div className="space-y-6 text-sm leading-relaxed text-muted">{children}</div>
      </div>
    </section>
  );
}
