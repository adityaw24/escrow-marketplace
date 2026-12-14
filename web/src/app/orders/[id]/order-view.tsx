"use client";

import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState } from "react";

import { FormError, FormField, textareaClass } from "@/components/form";
import { ClockIcon, ShieldIcon } from "@/components/icons";
import { StatusBadge } from "@/components/status-badge";
import { Alert, Button, ButtonLink, Card, EmptyState, Loading, PageHeader } from "@/components/ui";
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
      else setLoadError("Could not load this order. Please try again in a moment.");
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
      <EmptyState
        title={loadError}
        action={
          <ButtonLink href="/orders" variant="secondary">
            Back to orders
          </ButtonLink>
        }
      />
    );
  if (!detail) return <Loading />;

  const { order, available_actions: actions, events } = detail;
  const closed = order.status === "completed" || order.status === "cancelled";

  return (
    <>
      <PageHeader
        back={{ href: "/orders", label: "All orders" }}
        eyebrow={<StatusBadge status={order.status} />}
        title={order.title}
        description={`${order.my_role === "buyer" ? "You are the buyer" : "You are the seller"} · ordered ${formatDateTime(order.created_at)}`}
      />

      <div className="grid items-start gap-6 lg:grid-cols-[1fr_22rem]">
        <div className="min-w-0 space-y-6">
          {order.requirements && (
            <Card as="section" className="p-5">
              <p className="mb-1.5 text-xs font-semibold tracking-wide text-muted uppercase">Buyer requirements</p>
              <p className="text-sm leading-relaxed whitespace-pre-line">{order.requirements}</p>
            </Card>
          )}

          <ChatPanel
            orderId={order.id}
            myId={order.my_role === "buyer" ? order.buyer_id : order.seller_id}
            closed={order.status === "cancelled"}
          />

          <Card as="section" className="p-5 sm:p-6">
            <h2 className="mb-5 font-semibold">History</h2>
            <ol className="relative space-y-5 before:absolute before:top-2 before:bottom-2 before:left-[5px] before:w-px before:bg-line">
              {events.map((e, i) => (
                <li key={i} className="relative pl-6">
                  <span
                    className={`absolute top-1.5 left-0 size-[11px] rounded-full border-2 border-surface ${
                      i === events.length - 1 ? "bg-brand" : "bg-line-strong"
                    }`}
                  />
                  <p className="text-sm">
                    <span className="font-semibold">{e.actor_name}</span> {EVENT_LABEL[e.action] ?? e.action}
                  </p>
                  <p className="text-xs text-muted">{formatDateTime(e.created_at)}</p>
                  {e.note && (
                    <p className="mt-2 rounded-xl bg-subtle px-3 py-2 text-sm leading-relaxed whitespace-pre-line">
                      {e.note}
                    </p>
                  )}
                </li>
              ))}
            </ol>
          </Card>
        </div>

        <Card as="aside" className="p-5 sm:p-6 lg:sticky lg:top-24">
          <p className="text-sm text-muted">Amount</p>
          <p className="text-3xl font-extrabold tracking-tight tabular-nums">{formatRupiah(order.amount)}</p>
          <div className="mt-2 mb-5 space-y-1 text-sm text-muted">
            {order.my_role === "seller" && order.platform_fee > 0 && (
              <p>
                You receive{" "}
                <span className="font-semibold text-fg">{formatRupiah(order.amount - order.platform_fee)}</span> after a{" "}
                {formatRupiah(order.platform_fee)} platform fee.
              </p>
            )}
            {order.my_role === "buyer" && order.status !== "pending_payment" && order.status !== "cancelled" && (
              <p className="flex items-center gap-1.5">
                <ShieldIcon size={14} className="text-brand-text" />
                {order.status === "completed" ? "Released to the seller." : "Held in escrow until you accept the work."}
              </p>
            )}
            <p className="flex items-center gap-1.5">
              <ClockIcon size={14} />
              Delivery within {order.delivery_days} days
            </p>
          </div>

          {order.payment_due_at && (
            <Alert tone="warning" className="mb-4">
              {order.my_role === "buyer" ? "Pay before" : "Cancelled if not paid by"}{" "}
              {formatDateTime(order.payment_due_at)}
            </Alert>
          )}
          {order.auto_completes_at && (
            <Alert tone="info" className="mb-4">
              {order.my_role === "buyer"
                ? `Review the delivery by ${formatDateTime(order.auto_completes_at)}. After that it is accepted for you and the seller is paid.`
                : `Completes automatically on ${formatDateTime(order.auto_completes_at)} if the buyer does not respond.`}
            </Alert>
          )}

          <PaymentPanel order={order} onSettled={load} />
          <FormError message={actionError} />

          {actions.length === 0 ? (
            <p className="rounded-xl bg-subtle px-4 py-3 text-center text-sm text-muted">
              {closed ? "This order is closed." : "Waiting for the other party."}
            </p>
          ) : noteFor ? (
            <form
              onSubmit={(e) => {
                e.preventDefault();
                run(noteFor, note);
              }}
            >
              <FormField label={ORDER_ACTION[noteFor].needsNote}>
                <textarea
                  value={note}
                  onChange={(e) => setNote(e.target.value)}
                  rows={4}
                  maxLength={2000}
                  required
                  className={textareaClass}
                />
              </FormField>
              <div className="flex gap-2">
                <Button type="submit" loading={pending} className="flex-1">
                  {pending ? "Sending…" : ORDER_ACTION[noteFor].label}
                </Button>
                <Button type="button" variant="ghost" onClick={() => setNoteFor(null)}>
                  Back
                </Button>
              </div>
            </form>
          ) : (
            <div className="space-y-2">
              {actions.map((a) => {
                const meta = ORDER_ACTION[a];
                return (
                  <Button
                    key={a}
                    block
                    disabled={pending}
                    variant={meta.danger ? "danger" : "primary"}
                    onClick={() => (meta.needsNote ? setNoteFor(a) : run(a))}
                  >
                    {meta.label}
                  </Button>
                );
              })}
            </div>
          )}
          {actions.includes("pay") && (
            <p className="mt-3 text-xs text-muted">
              Development mode: payment is simulated until the payment gateway is connected.
            </p>
          )}
        </Card>
      </div>
    </>
  );
}
