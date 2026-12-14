"use client";

import { useEffect, useRef, useState } from "react";

import { FormError } from "@/components/form";
import { ApiError, paymentsApi, type Order, type Payment } from "@/lib/api";
import { formatDateTime, formatRupiah } from "@/lib/format";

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
      <p className="mb-4 rounded-md bg-emerald-50 p-3 text-sm text-emerald-800 dark:bg-emerald-950 dark:text-emerald-300">
        Paid {formatRupiah(payment.amount)}
        {payment.payment_method && <> via {payment.payment_method}</>}
        {payment.paid_at && <> on {formatDateTime(payment.paid_at)}</>}. The money is held until the buyer accepts the work.
      </p>
    );

  if (payment?.status === "refund_required")
    return (
      <p className="mb-4 rounded-md bg-amber-50 p-3 text-sm text-amber-800 dark:bg-amber-950 dark:text-amber-300">
        A payment arrived after this order was cancelled. It will be refunded.
      </p>
    );

  if (order.status !== "pending_payment") return null;

  if (order.my_role === "seller")
    return <p className="mb-4 text-sm opacity-70">Waiting for the buyer to pay. You can start once the payment is confirmed.</p>;

  return (
    <div className="mb-4">
      <FormError message={error} />
      {payment?.status === "pending" && payment.checkout_url ? (
        <>
          <a
            href={payment.checkout_url}
            className="mb-2 block w-full rounded-md bg-emerald-600 px-3 py-2 text-center text-sm font-medium text-white hover:bg-emerald-700"
          >
            Continue to payment
          </a>
          <p className="text-xs opacity-60">
            {payment.expires_at && <>Payment page open until {formatDateTime(payment.expires_at)}. </>}
            This page updates on its own once your payment is confirmed.
          </p>
        </>
      ) : (
        <>
          <button
            onClick={pay}
            disabled={busy}
            className="mb-2 w-full rounded-md bg-emerald-600 px-3 py-2 text-sm font-medium text-white hover:bg-emerald-700 disabled:opacity-60"
          >
            {busy ? "Opening payment page…" : "Pay with Xendit"}
          </button>
          <p className="text-xs opacity-60">
            {payment?.status === "expired" && "The previous payment page expired. "}
            {payment?.status === "failed" && "The previous payment attempt did not go through. "}
            QRIS, virtual account, e-wallet or card. Your money is held until you accept the work.
          </p>
        </>
      )}
    </div>
  );
}
