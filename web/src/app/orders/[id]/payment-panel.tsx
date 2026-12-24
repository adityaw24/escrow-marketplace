"use client";

import { useEffect, useRef, useState } from "react";

import { FormError } from "@/components/form";
import { CheckIcon, LockIcon } from "@/components/icons";
import { Alert, Button, buttonClass } from "@/components/ui";
import { ApiError, paymentsApi, type Order, type Payment } from "@/lib/api";
import { formatDateTime, formatPaymentMethod, formatRupiah } from "@/lib/format";

const POLL_EVERY_MS = 5_000;
const POLL_FOR_MS = 15 * 60_000;

type Props = {
  order: Order;
  /** Called when the payment settles, so the page reloads the order. */
  onSettled: () => void;
};

/**
 * Online payment through Xendit. Hidden when the API has no payment provider
 * (development uses the simulated "Pay now" action instead).
 */
export function PaymentPanel({ order, onSettled }: Props) {
  const [enabled, setEnabled] = useState(true);
  const [payment, setPayment] = useState<Payment | null | undefined>(undefined);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const onSettledRef = useRef(onSettled);

  useEffect(() => {
    onSettledRef.current = onSettled;
  }, [onSettled]);

  useEffect(() => {
    paymentsApi
      .get(order.id)
      .then(({ payment }) => setPayment(payment))
      .catch((err) => {
        if (err instanceof ApiError && err.status === 404) setEnabled(false);
        else setPayment(null);
      });
  }, [order.id]);

  // After the buyer returns from Xendit, the webhook (or the API's status
  // check) confirms the payment. Poll until it does, instead of trusting the redirect.
  const waiting = order.status === "pending_payment" && payment?.status === "pending";
  useEffect(() => {
    if (!waiting) return;
    const started = Date.now();
    const timer = setInterval(() => {
      if (Date.now() - started > POLL_FOR_MS) return clearInterval(timer);
      paymentsApi
        .get(order.id)
        .then(({ payment: latest }) => {
          setPayment(latest);
          if (latest && latest.status !== "pending") onSettledRef.current();
        })
        .catch(() => {});
    }, POLL_EVERY_MS);
    return () => clearInterval(timer);
  }, [waiting, order.id]);

  async function pay() {
    setBusy(true);
    setError(null);
    try {
      const { payment } = await paymentsApi.checkout(order.id);
      if (payment.checkout_url) window.location.assign(payment.checkout_url);
      else setPayment(payment);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Could not reach the server");
      setBusy(false);
    }
  }

  if (!enabled || payment === undefined) return null;

  if (payment?.status === "paid")
    return (
      <div className="mb-4 rounded-2xl border border-emerald-200 bg-emerald-50 p-4 dark:border-emerald-900 dark:bg-emerald-950/30">
        <p className="flex items-center gap-2 font-semibold text-emerald-700 dark:text-emerald-300">
          <span className="grid size-6 place-items-center rounded-full bg-emerald-500 text-white">
            <CheckIcon size={13} />
          </span>
          Paid {formatRupiah(payment.amount)}
        </p>
        <dl className="mt-3 space-y-1.5 text-sm">
          {payment.payment_method && (
            <div className="flex justify-between gap-3">
              <dt className="text-muted">Method</dt>
              <dd className="text-right font-medium">{formatPaymentMethod(payment.payment_method)}</dd>
            </div>
          )}
          {payment.paid_at && (
            <div className="flex justify-between gap-3">
              <dt className="text-muted">Paid at</dt>
              <dd className="text-right font-medium">{formatDateTime(payment.paid_at)}</dd>
            </div>
          )}
        </dl>
        <p className="mt-3 text-xs text-muted">Held in escrow until the buyer accepts the work.</p>
      </div>
    );

  if (payment?.status === "refund_required")
    return (
      <Alert tone="warning" className="mb-4">
        A payment arrived after this order was cancelled. It will be refunded.
      </Alert>
    );

  if (order.status !== "pending_payment") return null;

  if (order.my_role === "seller")
    return (
      <p className="mb-4 rounded-xl bg-subtle px-4 py-3 text-sm text-muted">
        Waiting for the buyer to pay. You can start once the payment is confirmed.
      </p>
    );

  return (
    <div className="mb-4">
      <FormError message={error} />
      {payment?.status === "pending" && payment.checkout_url ? (
        <>
          <a href={payment.checkout_url} className={buttonClass({ block: true, size: "lg" })}>
            <LockIcon />
            Continue to payment
          </a>
          <p className="mt-2 text-xs leading-relaxed text-muted">
            {payment.expires_at && <>Payment page open until {formatDateTime(payment.expires_at)}. </>}
            This page updates on its own once your payment is confirmed.
          </p>
        </>
      ) : (
        <>
          <Button onClick={pay} loading={busy} block size="lg">
            {!busy && <LockIcon />}
            {busy ? "Opening payment page…" : "Pay with Xendit"}
          </Button>
          <p className="mt-2 text-xs leading-relaxed text-muted">
            {payment?.status === "expired" && "The previous payment page expired. "}
            {payment?.status === "failed" && "The previous payment attempt did not go through. "}
            QRIS, virtual account, e-wallet or card. Your money is held until you accept the work.
          </p>
        </>
      )}
    </div>
  );
}

