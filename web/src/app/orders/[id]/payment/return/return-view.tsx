"use client";

import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";

import { AlertIcon, CheckIcon, ClockIcon } from "@/components/icons";
import { Button, ButtonLink, Card, Spinner } from "@/components/ui";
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
        <Panel title="Confirming your payment…" tone="neutral">
          <p>Checking with Xendit. This usually takes a few seconds; please keep this page open.</p>
        </Panel>
      );
    case "paid":
      return (
        <Panel title="Payment confirmed" tone="success">
          <p>
            {formatRupiah(phase.payment.amount)}
            {phase.payment.payment_method && <> via {phase.payment.payment_method}</>} is held in escrow until you
            accept the work. Taking you back to your order…
          </p>
          <div>{backLink("Go to the order now", "primary")}</div>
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

const TONE = {
  neutral: { ring: "bg-subtle text-muted", icon: <Spinner className="size-6" /> },
  waiting: { ring: "bg-sky-50 text-sky-700 dark:bg-sky-950/60 dark:text-sky-300", icon: <ClockIcon size={26} /> },
  success: { ring: "bg-brand-soft text-brand-text", icon: <CheckIcon size={26} /> },
  warning: {
    ring: "bg-amber-50 text-amber-700 dark:bg-amber-950/60 dark:text-amber-300",
    icon: <AlertIcon size={26} />,
  },
};

function Panel({ title, tone, children }: { title: string; tone: keyof typeof TONE; children: React.ReactNode }) {
  return (
    <Card as="section" className="p-8 text-center">
      <div aria-live="polite">
        <span className={`mx-auto mb-5 grid size-14 place-items-center rounded-full ${TONE[tone].ring}`}>
          {TONE[tone].icon}
        </span>
        <h1 className="mb-2 text-xl font-bold tracking-tight">{title}</h1>
        <div className="space-y-5 text-sm leading-relaxed text-muted">{children}</div>
      </div>
    </Card>
  );
}
