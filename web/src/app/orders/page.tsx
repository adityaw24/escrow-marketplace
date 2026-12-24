"use client";

import { ChevronRight, Inbox, Lock, SearchX, ShoppingCart, Store, Zap } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";

import { StatusBadge } from "@/components/status-badge";
import { ButtonLink, cn, Page, PageMessage, type Tone } from "@/components/ui";
import { ApiError, ordersApi, type Order } from "@/lib/api";
import { ORDER_STATUS, formatDateTime, formatRupiah } from "@/lib/format";
import { needsMyAction, nextStep, OPEN_STATUSES, ORDER_STEPS, orderProgress } from "@/lib/order-flow";

type Filter = "all" | "action" | "active" | "completed" | "cancelled";
type Side = "all" | "buyer" | "seller";

const FILTERS: { id: Filter; label: string; match: (o: Order) => boolean }[] = [
  { id: "all", label: "All", match: () => true },
  { id: "action", label: "Your turn", match: needsMyAction },
  { id: "active", label: "Active", match: (o) => o.status === "pending_payment" || OPEN_STATUSES.includes(o.status) },
  { id: "completed", label: "Completed", match: (o) => o.status === "completed" },
  { id: "cancelled", label: "Cancelled", match: (o) => o.status === "cancelled" },
];

const BAR: Record<Tone, string> = {
  neutral: "bg-slate-400 dark:bg-slate-500",
  brand: "bg-indigo-500",
  success: "bg-emerald-500",
  warning: "bg-amber-500",
  danger: "bg-red-500",
  info: "bg-sky-500",
  accent: "bg-violet-500",
};

export default function OrdersPage() {
  const router = useRouter();
  const [orders, setOrders] = useState<Order[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [filter, setFilter] = useState<Filter>("all");
  const [side, setSide] = useState<Side>("all");

  useEffect(() => {
    ordersApi
      .mine()
      .then(({ items }) => setOrders(items))
      .catch((err) => {
        if (err instanceof ApiError && err.status === 401) router.replace("/login");
        else setError("Could not load your orders. Please try again in a moment.");
      });
  }, [router]);

  if (error) return <PageMessage title="Something went wrong">{error}</PageMessage>;

  const sided = orders?.filter((o) => side === "all" || o.my_role === side) ?? [];
  const shown = sided.filter(FILTERS.find((f) => f.id === filter)!.match);
  const bothSides = !!orders?.some((o) => o.my_role === "buyer") && !!orders?.some((o) => o.my_role === "seller");
  const yourTurn = orders?.filter(needsMyAction).length ?? 0;
  const inEscrow =
    orders?.filter((o) => OPEN_STATUSES.includes(o.status)).reduce((sum, o) => sum + o.amount, 0) ?? 0;

  return (
    <Page width="xl">
      <header className="relative mb-8 overflow-hidden rounded-3xl border border-line bg-surface px-6 py-8 sm:px-10 sm:py-10">
        <div aria-hidden className="bg-glow absolute inset-0" />
        <div aria-hidden className="bg-grid absolute inset-0" />
        <div className="relative flex flex-wrap items-end justify-between gap-6">
          <div className="max-w-xl">
            <p className="flex items-center gap-2 text-xs font-bold tracking-widest text-brand-text uppercase">
              <Inbox size={14} />
              Your orders
            </p>
            <h1 className="mt-2 text-3xl font-extrabold tracking-tight sm:text-4xl">Orders</h1>
            <p className="mt-2 text-muted">Everything you are buying or selling, newest first.</p>
          </div>
          {orders && orders.length > 0 && (
            <dl className="flex gap-3">
              <HeaderStat icon={Zap} tone="warning" label="Your turn" value={String(yourTurn)} />
              <HeaderStat icon={Lock} tone="brand" label="In escrow" value={formatRupiah(inEscrow)} />
            </dl>
          )}
        </div>
      </header>

      {!orders ? (
        <div className="space-y-3" aria-label="Loading">
          <div className="h-9 w-80 max-w-full animate-pulse rounded-full bg-subtle" />
          {[0, 1, 2].map((i) => (
            <div key={i} className="h-32 animate-pulse rounded-3xl bg-subtle" />
          ))}
        </div>
      ) : orders.length === 0 ? (
        <div className="flex flex-col items-center rounded-3xl border border-dashed border-line-strong bg-surface/50 px-6 py-16 text-center">
          <span className="grid size-16 place-items-center rounded-2xl bg-brand-soft text-brand-text">
            <Inbox size={28} />
          </span>
          <p className="mt-4 text-lg font-semibold">No orders yet</p>
          <p className="mt-1 max-w-sm text-sm text-muted">
            When you order a service, or someone orders yours, it shows up here.
          </p>
          <ButtonLink href="/listings" className="mt-6">
            Browse services
          </ButtonLink>
        </div>
      ) : (
        <>
          <div className="mb-5 flex flex-wrap items-center justify-between gap-3">
            <div role="radiogroup" aria-label="Status" className="-mx-1 flex gap-1.5 overflow-x-auto px-1 pb-1 [scrollbar-width:none]">
              {FILTERS.map((f) => {
                const count = sided.filter(f.match).length;
                const active = filter === f.id;
                return (
                  <button
                    key={f.id}
                    role="radio"
                    aria-checked={active}
                    onClick={() => setFilter(f.id)}
                    className={cn(
                      "inline-flex shrink-0 items-center gap-1.5 rounded-full px-3.5 py-1.5 text-sm font-semibold whitespace-nowrap ring-1 transition-colors ring-inset",
                      active
                        ? "bg-brand text-brand-fg ring-brand"
                        : "bg-surface text-muted ring-line hover:text-fg hover:ring-line-strong",
                    )}
                  >
                    {f.label}
                    <span
                      className={cn(
                        "rounded-full px-1.5 text-[11px] tabular-nums",
                        active ? "bg-white/20" : f.id === "action" && count > 0 ? "bg-amber-500 text-white" : "bg-subtle",
                      )}
                    >
                      {count}
                    </span>
                  </button>
                );
              })}
            </div>

            {bothSides && (
              <div className="flex rounded-xl border border-line bg-surface p-1 text-sm font-semibold">
                {(["all", "buyer", "seller"] as Side[]).map((s) => (
                  <button
                    key={s}
                    onClick={() => setSide(s)}
                    aria-pressed={side === s}
                    className={cn(
                      "rounded-lg px-3 py-1 transition-colors",
                      side === s ? "bg-brand-soft text-brand-text" : "text-muted hover:text-fg",
                    )}
                  >
                    {s === "all" ? "All" : s === "buyer" ? "Buying" : "Selling"}
                  </button>
                ))}
              </div>
            )}
          </div>

          {shown.length === 0 ? (
            <div className="flex flex-col items-center rounded-3xl border border-dashed border-line-strong px-6 py-12 text-center">
              <SearchX size={26} className="text-faint" />
              <p className="mt-3 font-semibold">No orders here</p>
              <button onClick={() => setFilter("all")} className="mt-1 text-sm font-semibold text-brand-text hover:underline">
                Show all orders
              </button>
            </div>
          ) : (
            <ul className="space-y-3">
              {shown.map((o) => (
                <li key={o.id}>
                  <OrderCard order={o} />
                </li>
              ))}
            </ul>
          )}
        </>
      )}
    </Page>
  );
}

function HeaderStat({
  icon: Icon,
  tone,
  label,
  value,
}: {
  icon: typeof Zap;
  tone: "warning" | "brand";
  label: string;
  value: string;
}) {
  return (
    <div className="flex items-center gap-3 rounded-2xl border border-line bg-surface/80 px-4 py-3 backdrop-blur">
      <span
        className={cn(
          "grid size-9 place-items-center rounded-xl",
          tone === "warning"
            ? "bg-amber-50 text-amber-600 dark:bg-amber-950/60 dark:text-amber-300"
            : "bg-brand-soft text-brand-text",
        )}
      >
        <Icon size={17} />
      </span>
      <div>
        <dt className="text-xs text-muted">{label}</dt>
        <dd className="font-bold tabular-nums">{value}</dd>
      </div>
    </div>
  );
}

function OrderCard({ order: o }: { order: Order }) {
  const buying = o.my_role === "buyer";
  const mine = needsMyAction(o);
  const cancelled = o.status === "cancelled";
  const tone = ORDER_STATUS[o.status].tone;
  const stepIndex = ORDER_STEPS.findIndex((s) => s.status === o.status);
  const Icon = buying ? ShoppingCart : Store;

  return (
    <Link
      href={`/orders/${o.id}`}
      className={cn(
        "group relative block overflow-hidden rounded-3xl border bg-surface p-5 shadow-sm transition hover:-translate-y-0.5 hover:shadow-md sm:p-6",
        mine ? "border-amber-400/60 dark:border-amber-500/40" : "border-line hover:border-brand/40",
      )}
    >
      {mine && <span aria-hidden className="absolute inset-y-0 left-0 w-1 bg-amber-500" />}

      <div className="flex items-start gap-4">
        <span
          className={cn(
            "grid size-11 shrink-0 place-items-center rounded-2xl",
            buying
              ? "bg-sky-50 text-sky-600 dark:bg-sky-950/60 dark:text-sky-300"
              : "bg-violet-50 text-violet-600 dark:bg-violet-950/60 dark:text-violet-300",
          )}
        >
          <Icon size={20} />
        </span>

        <div className="min-w-0 flex-1">
          <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
            <h2 className="line-clamp-2 text-base font-semibold group-hover:text-brand-text sm:truncate sm:text-lg">{o.title}</h2>
            {mine && (
              <span className="rounded-full bg-amber-500 px-2 py-0.5 text-[10px] font-bold tracking-wide text-white uppercase">
                Your turn
              </span>
            )}
          </div>
          <p className="mt-0.5 text-xs text-muted">
            {buying ? "You're buying" : "You're selling"}
            <span className="hidden sm:inline"> · #{o.id.slice(0, 8)}</span> · {formatDateTime(o.created_at)}
          </p>
        </div>

        <div className="shrink-0 text-right">
          <p className="text-base font-extrabold tracking-tight tabular-nums sm:text-lg">{formatRupiah(o.amount)}</p>
          <div className="mt-1 hidden sm:block">
            <StatusBadge status={o.status} />
          </div>
        </div>
        <ChevronRight
          size={18}
          className="mt-2 hidden shrink-0 text-faint transition-transform group-hover:translate-x-0.5 sm:block"
        />
      </div>

      {/* Progress along the escrow flow */}
      <div className="mt-5">
        {cancelled ? (
          <div className="h-1.5 rounded-full bg-subtle" />
        ) : (
          <div className="relative h-1.5 rounded-full bg-subtle">
            <div
              className={cn("absolute inset-y-0 left-0 rounded-full transition-all", BAR[tone])}
              style={{ width: `${Math.max(4, orderProgress(o.status) * 100)}%` }}
            />
          </div>
        )}
        <ol className="mt-2 hidden justify-between text-[11px] font-medium sm:flex">
          {ORDER_STEPS.map((s, i) => (
            <li
              key={s.status}
              className={cn(!cancelled && i <= stepIndex ? "text-fg" : "text-faint", i === stepIndex && !cancelled && "font-bold")}
            >
              {s.label}
            </li>
          ))}
        </ol>
      </div>

      <p className={cn("mt-3 text-sm", mine ? "font-medium text-amber-700 dark:text-amber-300" : "text-muted")}>
        <span className="sm:hidden">
          <StatusBadge status={o.status} />{" "}
        </span>
        {nextStep(o)}
      </p>
    </Link>
  );
}
