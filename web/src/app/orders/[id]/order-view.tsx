"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState } from "react";

import { FormError, inputClass } from "@/components/form";
import { StatusBadge } from "@/components/status-badge";
import { ApiError, ordersApi, type OrderAction, type OrderDetail } from "@/lib/api";
import { EVENT_LABEL, ORDER_ACTION, formatDateTime, formatRupiah } from "@/lib/format";

import { ChatPanel } from "./chat-panel";
import { PaymentPanel } from "./payment-panel";

export function OrderView({ id }: { id: string }) {
  const router = useRouter();
  const [detail, setDetail] = useState<OrderDetail | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [actionError, setActionError] = useState<string | null>(null);
  const [noteFor, setNoteFor] = useState<OrderAction | null>(null);
  const [note, setNote] = useState("");
  const [pending, setPending] = useState(false);

  const onLoadError = useCallback(
    (err: unknown) => {
      if (err instanceof ApiError && err.status === 401) router.replace("/login");
      else if (err instanceof ApiError && err.status === 404) setLoadError("Order not found.");
      else setLoadError("Could not load this order. Is the API running?");
    },
    [router],
  );

  useEffect(() => {
    ordersApi.get(id).then(setDetail).catch(onLoadError);
  }, [id, onLoadError]);

  const load = () => ordersApi.get(id).then(setDetail).catch(onLoadError);

  async function run(action: OrderAction, withNote = "") {
    const meta = ORDER_ACTION[action];
    if (meta.confirm && !confirm(meta.confirm)) return;
    setPending(true);
    setActionError(null);
    try {
      await ordersApi.act(id, action, withNote);
      setNoteFor(null);
      setNote("");
      await load();
    } catch (err) {
      setActionError(err instanceof ApiError ? err.message : "Could not reach the server");
      // Someone else may have changed the order; show its current state.
      if (err instanceof ApiError && err.status === 409) await load();
    } finally {
      setPending(false);
    }
  }

  if (loadError)
    return (
      <p>
        {loadError}{" "}
        <Link href="/orders" className="text-emerald-700 underline dark:text-emerald-400">
          Back to orders
        </Link>
      </p>
    );
  if (!detail) return <p className="text-sm opacity-60">Loading…</p>;

  const { order, available_actions: actions, events } = detail;

  return (
    <div className="grid gap-8 md:grid-cols-[1fr_18rem]">
      <section>
        <Link href="/orders" className="mb-4 inline-block text-sm opacity-70 hover:opacity-100">
          ← All orders
        </Link>
        <div className="mb-2">
          <StatusBadge status={order.status} />
        </div>
        <h1 className="mb-1 text-2xl font-semibold">{order.title}</h1>
        <p className="mb-6 text-sm opacity-60">
          {order.my_role === "buyer" ? "You are the buyer" : "You are the seller"} · ordered {formatDateTime(order.created_at)}
        </p>

        {order.requirements && (
          <div className="mb-8 rounded-xl border border-black/10 p-4 dark:border-white/15">
            <p className="mb-1 text-xs font-medium uppercase tracking-wide opacity-60">Buyer requirements</p>
            <p className="whitespace-pre-line text-sm">{order.requirements}</p>
          </div>
        )}

        <ChatPanel
          orderId={order.id}
          myId={order.my_role === "buyer" ? order.buyer_id : order.seller_id}
          closed={order.status === "cancelled"}
        />

        <h2 className="mb-3 font-medium">History</h2>
        <ol className="space-y-4 border-l border-black/10 pl-5 dark:border-white/15">
          {events.map((e, i) => (
            <li key={i} className="relative">
              <span className="absolute -left-[1.45rem] top-1.5 size-2 rounded-full bg-emerald-600" />
              <p className="text-sm">
                <span className="font-medium">{e.actor_name}</span> {EVENT_LABEL[e.action] ?? e.action}
              </p>
              <p className="text-xs opacity-60">{formatDateTime(e.created_at)}</p>
              {e.note && <p className="mt-1 whitespace-pre-line rounded-md bg-black/[0.03] p-2 text-sm dark:bg-white/[0.05]">{e.note}</p>}
            </li>
          ))}
        </ol>
      </section>

      <aside className="h-fit rounded-xl border border-black/10 p-5 dark:border-white/15">
        <p className="text-sm opacity-60">Amount</p>
        <p className="mb-1 text-2xl font-semibold">{formatRupiah(order.amount)}</p>
        {order.my_role === "seller" && order.platform_fee > 0 && (
          <p className="text-sm opacity-70">
            You receive {formatRupiah(order.amount - order.platform_fee)} after a{" "}
            {formatRupiah(order.platform_fee)} platform fee
          </p>
        )}
        {order.my_role === "buyer" && order.status !== "pending_payment" && order.status !== "cancelled" && (
          <p className="text-sm opacity-70">
            {order.status === "completed"
              ? "Released to the seller."
              : "Held in escrow until you accept the work."}
          </p>
        )}
        <p className="mb-5 text-sm opacity-70">Delivery within {order.delivery_days} days</p>
        {order.payment_due_at && (
          <p className="mb-4 rounded-md bg-amber-50 px-3 py-2 text-sm text-amber-900 dark:bg-amber-950 dark:text-amber-200">
            {order.my_role === "buyer" ? "Pay before" : "Cancelled if not paid by"} {formatDateTime(order.payment_due_at)}
          </p>
        )}
        {order.auto_completes_at && (
          <p className="mb-4 rounded-md bg-violet-50 px-3 py-2 text-sm text-violet-900 dark:bg-violet-950 dark:text-violet-200">
            {order.my_role === "buyer"
              ? `Review the delivery by ${formatDateTime(order.auto_completes_at)}. After that it is accepted for you and the seller is paid.`
              : `Completes automatically on ${formatDateTime(order.auto_completes_at)} if the buyer does not respond.`}
          </p>
        )}

        <PaymentPanel order={order} onSettled={load} />
        <FormError message={actionError} />

        {actions.length === 0 ? (
          <p className="text-sm opacity-60">
            {order.status === "completed" || order.status === "cancelled"
              ? "This order is closed."
              : "Waiting for the other party."}
          </p>
        ) : noteFor ? (
          <form
            onSubmit={(e) => {
              e.preventDefault();
              run(noteFor, note);
            }}
          >
            <label className="mb-3 block text-sm">
              <span className="mb-1 block font-medium">{ORDER_ACTION[noteFor].needsNote}</span>
              <textarea value={note} onChange={(e) => setNote(e.target.value)} rows={4} maxLength={2000} required className={inputClass} />
            </label>
            <div className="flex gap-2">
              <button disabled={pending} className="flex-1 rounded-md bg-emerald-600 px-3 py-2 text-sm font-medium text-white disabled:opacity-60">
                {pending ? "Sending…" : ORDER_ACTION[noteFor].label}
              </button>
              <button type="button" onClick={() => setNoteFor(null)} className="rounded-md border border-black/15 px-3 py-2 text-sm dark:border-white/20">
                Back
              </button>
            </div>
          </form>
        ) : (
          <div className="space-y-2">
            {actions.map((a) => {
              const meta = ORDER_ACTION[a];
              return (
                <button
                  key={a}
                  disabled={pending}
                  onClick={() => (meta.needsNote ? setNoteFor(a) : run(a))}
                  className={
                    meta.danger
                      ? "w-full rounded-md border border-red-300 px-3 py-2 text-sm text-red-700 disabled:opacity-60 dark:border-red-800 dark:text-red-400"
                      : "w-full rounded-md bg-emerald-600 px-3 py-2 text-sm font-medium text-white hover:bg-emerald-700 disabled:opacity-60"
                  }
                >
                  {meta.label}
                </button>
              );
            })}
          </div>
        )}
        {actions.includes("pay") && (
          <p className="mt-3 text-xs opacity-60">Development mode: payment is simulated until the payment gateway is connected.</p>
        )}
      </aside>
    </div>
  );
}
