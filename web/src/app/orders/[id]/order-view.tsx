"use client";

import { useRouter } from "next/navigation";
import { useCallback, useEffect, useRef, useState } from "react";

import {
  ArrowLeft,
  Ban,
  Check,
  CircleCheck,
  Clock,
  FileText,
  Handshake,
  History,
  Lock,
  type LucideIcon,
  Package,
  Play,
  RotateCcw,
  ShieldCheck,
  ShoppingCart,
  Store,
  Wallet,
  Zap,
} from "lucide-react";
import Link from "next/link";

import { FormError, FormField, textareaClass } from "@/components/form";
import { StatusBadge } from "@/components/status-badge";
import { Alert, Button, ButtonLink, cn, EmptyState } from "@/components/ui";
import { ApiError, ordersApi, type OrderAction, type OrderDetail, type OrderEvent } from "@/lib/api";
import { EVENT_LABEL, ORDER_ACTION, formatDateTime, formatPaymentMethod, formatRupiah } from "@/lib/format";
import { needsMyAction, nextStep, ORDER_STEPS } from "@/lib/order-flow";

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
  if (!detail) return <OrderSkeleton />;

  const { order, available_actions: actions, events } = detail;
  const closed = order.status === "completed" || order.status === "cancelled";
  const cancelled = order.status === "cancelled";
  const buying = order.my_role === "buyer";
  const mine = needsMyAction(order);
  const stepIndex = ORDER_STEPS.findIndex((s) => s.status === order.status);

  return (
    <>
      <Link
        href="/orders"
        className="mb-5 inline-flex items-center gap-1.5 text-sm font-medium text-muted transition-colors hover:text-fg"
      >
        <ArrowLeft size={15} />
        All orders
      </Link>

      {/* Header with the escrow flow */}
      <header className="relative mb-6 overflow-hidden rounded-3xl border border-line bg-surface px-6 py-7 sm:px-8 sm:py-8">
        <div aria-hidden className="bg-glow absolute inset-0" />
        <div aria-hidden className="bg-grid absolute inset-0" />
        <div className="relative">
          <div className="flex flex-wrap items-center gap-2">
            <StatusBadge status={order.status} />
            <span
              className={cn(
                "inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-xs font-semibold ring-1 ring-inset",
                buying
                  ? "bg-sky-50 text-sky-700 ring-sky-200 dark:bg-sky-950/60 dark:text-sky-300 dark:ring-sky-900"
                  : "bg-violet-50 text-violet-700 ring-violet-200 dark:bg-violet-950/60 dark:text-violet-300 dark:ring-violet-900",
              )}
            >
              {buying ? <ShoppingCart size={12} /> : <Store size={12} />}
              {buying ? "You're buying" : "You're selling"}
            </span>
          </div>
          <h1 className="mt-3 text-2xl font-extrabold tracking-tight text-balance sm:text-4xl">{order.title}</h1>
          <p className="mt-2 flex flex-wrap gap-x-4 gap-y-1 text-sm text-muted">
            <span className="font-mono text-xs leading-5">#{order.id.slice(0, 8)}</span>
            <span>Ordered {formatDateTime(order.created_at)}</span>
            <span className="inline-flex items-center gap-1">
              <Clock size={14} />
              {order.delivery_days} {order.delivery_days === 1 ? "day" : "days"} delivery
            </span>
          </p>

          {cancelled ? (
            <div className="mt-6 flex items-center gap-3 rounded-2xl border border-line bg-subtle/80 p-4 text-sm text-muted">
              <Ban size={18} className="shrink-0" />
              This order was cancelled. No money is held for it.
            </div>
          ) : (
            <ol className="mt-7 grid grid-cols-5 gap-1">
              {ORDER_STEPS.map((s, i) => {
                // Steps up to the status are done; the one after it is where the order is now.
                const done = i <= stepIndex;
                const current = i === stepIndex + 1;
                const Icon = STEP_ICON[s.status];
                return (
                  <li key={s.status} className="relative flex flex-col items-center text-center">
                    {i > 0 && (
                      <span
                        aria-hidden
                        className={cn(
                          "absolute top-4 right-1/2 h-0.5 w-full -translate-y-1/2",
                          i <= stepIndex
                            ? "bg-gradient-to-r from-indigo-500 to-violet-500"
                            : "bg-line-strong",
                        )}
                      />
                    )}
                    <span
                      className={cn(
                        "relative grid size-8 place-items-center rounded-full ring-4 ring-surface transition-colors",
                        done && "bg-gradient-to-br from-indigo-500 to-violet-600 text-white",
                        current &&
                          (mine
                            ? "bg-amber-500 text-white shadow-lg shadow-amber-500/30"
                            : "bg-brand-soft text-brand-text ring-brand/30"),
                        !done && !current && "bg-subtle text-faint",
                      )}
                    >
                      {done ? <Check size={15} strokeWidth={3} /> : <Icon size={15} />}
                    </span>
                    <span
                      className={cn(
                        "mt-2 text-[11px] font-semibold sm:text-xs",
                        current ? "text-fg" : done ? "text-muted" : "text-faint",
                      )}
                    >
                      {s.label}
                    </span>
                  </li>
                );
              })}
            </ol>
          )}
        </div>
      </header>

      {/* What happens next */}
      {!cancelled && (
        <div
          className={cn(
            "mb-6 flex items-center gap-4 rounded-3xl border p-4 sm:p-5",
            mine
              ? "border-amber-300 bg-amber-50 dark:border-amber-500/40 dark:bg-amber-950/30"
              : order.status === "completed"
                ? "border-emerald-200 bg-emerald-50 dark:border-emerald-900 dark:bg-emerald-950/30"
                : "border-line bg-surface",
          )}
        >
          <span
            className={cn(
              "grid size-10 shrink-0 place-items-center rounded-xl",
              mine
                ? "bg-amber-500 text-white"
                : order.status === "completed"
                  ? "bg-emerald-500 text-white"
                  : "bg-brand-soft text-brand-text",
            )}
          >
            {mine ? <Zap size={18} /> : order.status === "completed" ? <CircleCheck size={18} /> : <Clock size={18} />}
          </span>
          <div className="min-w-0">
            <p className="text-xs font-bold tracking-wider text-muted uppercase">
              {mine ? "Your turn" : order.status === "completed" ? "All done" : "Next step"}
            </p>
            <p className="font-semibold">{nextStep(order)}</p>
          </div>
        </div>
      )}

      <div className="grid items-start gap-6 lg:grid-cols-[minmax(0,1fr)_24rem]">
        <div className="min-w-0 space-y-6">
          {order.requirements && (
            <section className="rounded-3xl border border-line bg-surface p-5 shadow-sm sm:p-6">
              <h2 className="mb-3 flex items-center gap-2.5 font-semibold">
                <span className="grid size-8 place-items-center rounded-lg bg-brand-soft text-brand-text">
                  <FileText size={16} />
                </span>
                What the buyer needs
              </h2>
              <p className="rounded-2xl bg-subtle/70 px-4 py-3 text-sm leading-relaxed whitespace-pre-line">
                {order.requirements}
              </p>
            </section>
          )}

          <ChatPanel
            orderId={order.id}
            myId={buying ? order.buyer_id : order.seller_id}
            closed={cancelled}
          />

          <HistoryPanel events={events} />
        </div>

        <aside className="order-first overflow-hidden rounded-3xl border border-line bg-surface shadow-lg shadow-indigo-500/5 lg:sticky lg:top-24 lg:order-none">
          <div className="border-b border-line bg-gradient-to-br from-indigo-500/10 via-violet-500/5 to-transparent p-6">
            <p className="text-sm text-muted">Amount</p>
            <p className="text-4xl font-extrabold tracking-tight tabular-nums">{formatRupiah(order.amount)}</p>
            {buying && !cancelled && order.status !== "pending_payment" && (
              <p
                className={cn(
                  "mt-3 inline-flex items-center gap-1.5 rounded-full px-3 py-1 text-xs font-semibold ring-1 ring-inset",
                  order.status === "completed"
                    ? "bg-emerald-50 text-emerald-700 ring-emerald-200 dark:bg-emerald-950/60 dark:text-emerald-300 dark:ring-emerald-900"
                    : "bg-brand-soft text-brand-text ring-indigo-200 dark:ring-indigo-900",
                )}
              >
                {order.status === "completed" ? <CircleCheck size={13} /> : <ShieldCheck size={13} />}
                {order.status === "completed" ? "Released to the seller" : "Held in escrow until you accept"}
              </p>
            )}
            {order.my_role === "seller" && order.platform_fee > 0 && (
              <dl className="mt-4 space-y-1.5 text-sm">
                <div className="flex justify-between text-muted">
                  <dt>Platform fee</dt>
                  <dd className="tabular-nums">− {formatRupiah(order.platform_fee)}</dd>
                </div>
                <div className="flex justify-between border-t border-line pt-1.5 font-semibold">
                  <dt>You receive</dt>
                  <dd className="tabular-nums">{formatRupiah(order.amount - order.platform_fee)}</dd>
                </div>
              </dl>
            )}
          </div>

          <div className="p-6">
            {order.payment_due_at && (
              <Alert tone="warning" className="mb-4">
                {buying ? "Pay before" : "Cancelled if not paid by"} {formatDateTime(order.payment_due_at)}
              </Alert>
            )}
            {order.auto_completes_at && (
              <Alert tone="info" className="mb-4">
                {buying
                  ? `Review the delivery by ${formatDateTime(order.auto_completes_at)}. After that it is accepted for you and the seller is paid.`
                  : `Completes automatically on ${formatDateTime(order.auto_completes_at)} if the buyer does not respond.`}
              </Alert>
            )}

            <PaymentPanel order={order} onSettled={load} />
            <FormError message={actionError} />

            {actions.length === 0 ? (
              <p className="flex items-center justify-center gap-2 rounded-2xl bg-subtle px-4 py-3 text-center text-sm text-muted">
                {closed ? <Lock size={14} /> : <Clock size={14} />}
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
                      size={meta.danger ? "md" : "lg"}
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
          </div>
        </aside>
      </div>
    </>
  );
}

const STEP_ICON: Record<string, LucideIcon> = {
  pending_payment: FileText,
  paid: Wallet,
  in_progress: Play,
  delivered: Package,
  completed: Handshake,
};

const EVENT_ICON: Record<string, LucideIcon> = {
  create: FileText,
  pay: Wallet,
  cancel: Ban,
  expire: Ban,
  start: Play,
  deliver: Package,
  request_revision: RotateCcw,
  accept: Handshake,
  auto_accept: CircleCheck,
};

const HISTORY_PAGE = 5;

/** Turns the API's "Paid via xendit (QR_CODE QRIS)" into "Paid via Xendit (QR Code · QRIS)". */
function readableNote(note: string): string {
  return note.replace(/^Paid via xendit \((.+)\)$/i, (_, method: string) => `Paid via Xendit (${formatPaymentMethod(method)})`);
}

/** Order history, newest first. Shows a few events and loads older ones as the list scrolls into view. */
function HistoryPanel({ events }: { events: OrderEvent[] }) {
  const [visible, setVisible] = useState(HISTORY_PAGE);
  const sentinel = useRef<HTMLLIElement>(null);
  const newestFirst = [...events].sort((a, b) => b.created_at.localeCompare(a.created_at));
  const shown = newestFirst.slice(0, visible);
  const more = newestFirst.length - shown.length;

  useEffect(() => {
    const el = sentinel.current;
    if (!el || more <= 0) return;
    const observer = new IntersectionObserver(
      (entries) => {
        if (entries.some((e) => e.isIntersecting)) setVisible((v) => v + HISTORY_PAGE);
      },
      { rootMargin: "120px" },
    );
    observer.observe(el);
    return () => observer.disconnect();
  }, [more]);

  return (
    <section className="rounded-3xl border border-line bg-surface p-5 shadow-sm sm:p-6">
      <h2 className="mb-5 flex items-center gap-2.5 font-semibold">
        <span className="grid size-8 place-items-center rounded-lg bg-brand-soft text-brand-text">
          <History size={16} />
        </span>
        <span className="flex-1">History</span>
        <span className="text-xs font-medium text-faint">Newest first</span>
      </h2>
      <ol className="relative space-y-5 before:absolute before:top-4 before:bottom-4 before:left-4 before:w-px before:bg-line">
        {shown.map((e, i) => {
          const Icon = EVENT_ICON[e.action] ?? Clock;
          const latest = i === 0;
          return (
            <li key={`${e.created_at}-${e.action}-${i}`} className="relative flex gap-4">
              <span
                className={cn(
                  "relative grid size-8 shrink-0 place-items-center rounded-full ring-4 ring-surface",
                  latest ? "bg-brand text-brand-fg" : "bg-subtle text-muted",
                )}
              >
                <Icon size={14} />
              </span>
              <div className="min-w-0 flex-1 pt-1">
                <p className="text-sm">
                  <span className="font-semibold">{e.actor_name}</span> {EVENT_LABEL[e.action] ?? e.action}
                  {latest && (
                    <span className="ml-2 rounded-full bg-brand-soft px-2 py-0.5 align-middle text-[10px] font-bold text-brand-text uppercase">
                      Latest
                    </span>
                  )}
                </p>
                <p className="text-xs text-muted">{formatDateTime(e.created_at)}</p>
                {e.note && (
                  <p className="mt-2 rounded-xl bg-subtle px-3 py-2 text-sm leading-relaxed whitespace-pre-line">
                    {readableNote(e.note)}
                  </p>
                )}
              </div>
            </li>
          );
        })}
        {more > 0 && (
          <li ref={sentinel} className="relative flex gap-4">
            <span className="relative grid size-8 shrink-0 place-items-center rounded-full bg-subtle ring-4 ring-surface">
              <span className="size-3.5 animate-spin rounded-full border-2 border-faint border-t-transparent" />
            </span>
            <button
              type="button"
              onClick={() => setVisible((v) => v + HISTORY_PAGE)}
              className="pt-1.5 text-sm font-semibold text-brand-text hover:underline"
            >
              Load {Math.min(more, HISTORY_PAGE)} older {more === 1 ? "event" : "events"}
            </button>
          </li>
        )}
      </ol>
    </section>
  );
}

function OrderSkeleton() {
  return (
    <div aria-label="Loading">
      <div className="mb-5 h-5 w-24 animate-pulse rounded bg-subtle" />
      <div className="mb-6 h-60 animate-pulse rounded-3xl bg-subtle" />
      <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_24rem]">
        <div className="space-y-6">
          <div className="h-28 animate-pulse rounded-3xl bg-subtle" />
          <div className="h-80 animate-pulse rounded-3xl bg-subtle" />
        </div>
        <div className="h-96 animate-pulse rounded-3xl bg-subtle" />
      </div>
    </div>
  );
}
