"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";

import { ApiError, paymentsApi, type Payment } from "@/lib/api";
import { formatRupiah } from "@/lib/format";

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
          if (payment.status === "paid")
            return setPhase({ kind: "paid", payment });
          if (payment.status !== "pending")
            return setPhase({ kind: "closed", payment });
        } catch (err) {
          if (cancelled) return;
          if (err instanceof ApiError && err.status === 401)
            return router.replace("/login");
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
    const timer = setTimeout(
      () => router.replace(orderHref),
      REDIRECT_AFTER_MS,
    );
    return () => clearTimeout(timer);
  }, [phase.kind, orderHref, router]);

  function checkAgain() {
    setPhase({ kind: "checking" });
    setRound((r) => r + 1);
  }

  const backLink = (label: string) => (
    <Link
      href={orderHref}
      className="text-sm text-emerald-700 underline dark:text-emerald-400"
    >
      {label}
    </Link>
  );

  switch (phase.kind) {
    case "checking":
      return (
        <Panel title="Confirming your payment…" tone="neutral">
          <p>
            Checking with Xendit. This usually takes a few seconds; please keep
            this page open.
          </p>
        </Panel>
      );
    case "paid":
      return (
        <Panel title="Payment confirmed" tone="success">
          <p className="mb-3">
            {formatRupiah(phase.payment.amount)}
            {phase.payment.payment_method && (
              <> via {phase.payment.payment_method}</>
            )}{" "}
            is held in escrow until you accept the work. Taking you back to your
            order…
          </p>
          {backLink("Go to the order now")}
        </Panel>
      );
    case "not_completed":
      return (
        <Panel title="Payment not completed" tone="warning">
          <p className="mb-3">
            The payment page was closed before the payment went through. No
            money was taken; you can pay again from the order.
          </p>
          {backLink("Back to the order")}
        </Panel>
      );
    case "closed":
      return (
        <Panel
          title={
            phase.payment.status === "refund_required"
              ? "Payment will be refunded"
              : "Payment not completed"
          }
          tone="warning"
        >
          <p className="mb-3">
            {phase.payment.status === "expired" &&
              "This payment page expired before it was paid. Start a new payment from the order."}
            {phase.payment.status === "failed" &&
              "This payment did not go through. Start a new payment from the order."}
            {phase.payment.status === "refund_required" &&
              "Your payment arrived after the order was cancelled, so it will be refunded."}
          </p>
          {backLink("Back to the order")}
        </Panel>
      );
    case "waiting":
      return (
        <Panel title="Waiting for confirmation" tone="neutral">
          <p className="mb-3">
            Xendit has not confirmed the payment yet. Some methods, such as bank
            transfers, take a few minutes. If you paid, the order updates on its
            own; you do not need to pay again.
          </p>
          <div className="flex items-center gap-4">
            <button
              onClick={checkAgain}
              className="rounded-md bg-emerald-600 px-3 py-1.5 text-sm font-medium text-white hover:bg-emerald-700"
            >
              Check again
            </button>
            {backLink("Back to the order")}
          </div>
        </Panel>
      );
    case "error":
      return (
        <Panel title="Could not check the payment" tone="warning">
          <p className="mb-3">
            {phase.message} If you paid, the order still updates once Xendit
            confirms it.
          </p>
          <div className="flex items-center gap-4">
            <button onClick={checkAgain} className="text-sm underline">
              Try again
            </button>
            {backLink("Back to the order")}
          </div>
        </Panel>
      );
  }
}

const TONE = {
  neutral: "border-black/10 dark:border-white/15",
  success:
    "border-emerald-300 bg-emerald-50 text-emerald-900 dark:border-emerald-800 dark:bg-emerald-950 dark:text-emerald-200",
  warning:
    "border-amber-300 bg-amber-50 text-amber-900 dark:border-amber-800 dark:bg-amber-950 dark:text-amber-200",
};

function Panel({
  title,
  tone,
  children,
}: {
  title: string;
  tone: keyof typeof TONE;
  children: React.ReactNode;
}) {
  return (
    <section
      className={`rounded-lg border p-6 text-sm ${TONE[tone]}`}
      aria-live="polite"
    >
      <h1 className="mb-2 text-lg font-semibold">{title}</h1>
      {children}
    </section>
  );
}
