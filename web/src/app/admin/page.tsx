"use client";

import {
  Banknote,
  Check,
  ChevronRight,
  CircleCheck,
  Coins,
  Copy,
  CreditCard,
  Landmark,
  LayoutDashboard,
  Lock,
  type LucideIcon,
  Plus,
  Receipt,
  RefreshCw,
  Scale,
  Send,
  Shield,
  ShieldCheck,
  ShoppingBag,
  ShoppingCart,
  Store,
  TrendingUp,
  TriangleAlert,
  Users,
  Webhook,
} from "lucide-react";
import Link from "next/link";
import { useEffect, useState, type ReactNode } from "react";

import { StatusBadge } from "@/components/status-badge";
import { Alert, Badge, Button, cn, EmptyState, Page, type Tone } from "@/components/ui";
import {
  adminApi,
  API_URL,
  ApiError,
  type AdminOrder,
  type AdminOverview,
  type AdminPayment,
  type AdminPayout,
  type ProviderEvent,
} from "@/lib/api";
import { ORDER_STATUS, formatDateTime, formatRupiah } from "@/lib/format";

import { AccessMessage, useAdmin } from "./use-admin";

type Tab = "overview" | "orders" | "payments" | "payouts" | "webhooks";

const TABS: { id: Tab; label: string; icon: LucideIcon }[] = [
  { id: "overview", label: "Overview", icon: LayoutDashboard },
  { id: "orders", label: "Orders", icon: ShoppingBag },
  { id: "payments", label: "Payments", icon: CreditCard },
  { id: "payouts", label: "Payouts", icon: Banknote },
  { id: "webhooks", label: "Webhooks", icon: Webhook },
];

const isTab = (v: string): v is Tab => TABS.some((t) => t.id === v);

/* Shared look ---------------------------------------------------------------- */

const TONE_BAR: Record<Tone, string> = {
  neutral: "bg-slate-400 dark:bg-slate-500",
  brand: "bg-indigo-500",
  success: "bg-emerald-500",
  warning: "bg-amber-500",
  danger: "bg-red-500",
  info: "bg-sky-500",
  accent: "bg-violet-500",
};

const TONE_TILE: Record<Tone, string> = {
  neutral: "bg-slate-100 text-slate-600 dark:bg-slate-800 dark:text-slate-300",
  brand: "bg-brand-soft text-brand-text",
  success: "bg-emerald-50 text-emerald-600 dark:bg-emerald-950/60 dark:text-emerald-300",
  warning: "bg-amber-50 text-amber-600 dark:bg-amber-950/60 dark:text-amber-300",
  danger: "bg-red-50 text-red-600 dark:bg-red-950/60 dark:text-red-300",
  info: "bg-sky-50 text-sky-600 dark:bg-sky-950/60 dark:text-sky-300",
  accent: "bg-violet-50 text-violet-600 dark:bg-violet-950/60 dark:text-violet-300",
};

const tableClass =
  "w-full text-left text-sm [&_td]:px-5 [&_td]:py-3.5 [&_td]:align-middle [&_th]:px-5 [&_th]:py-3 [&_th]:text-[11px] " +
  "[&_th]:font-semibold [&_th]:tracking-wider [&_th]:text-faint [&_th]:uppercase [&_thead]:bg-subtle/70";
const rowClass = "border-t border-line transition-colors hover:bg-brand-soft/40";
const linkClass = "font-semibold hover:text-brand-text";

const PAYMENT_TONE: Record<string, Tone> = {
  pending: "warning",
  paid: "success",
  expired: "neutral",
  failed: "danger",
  refund_required: "danger",
};

const PAYOUT_TONE: Record<string, Tone> = {
  pending: "warning",
  processing: "info",
  succeeded: "success",
  failed: "danger",
  reversed: "danger",
};

/** Tone for a raw Xendit status such as PAID, EXPIRED or FAILED. */
function providerTone(status: string): Tone {
  const s = status.toUpperCase();
  if (["PAID", "SETTLED", "SUCCEEDED", "COMPLETED"].includes(s)) return "success";
  if (["FAILED", "REVERSED", "VOIDED"].includes(s)) return "danger";
  if (["PENDING", "ACCEPTED", "REQUESTED"].includes(s)) return "warning";
  if (s === "PROCESSING") return "info";
  return "neutral";
}

const humanize = (s: string) => s.replaceAll("_", " ").replace(/^./, (c) => c.toUpperCase());

/* Page ----------------------------------------------------------------------- */

export default function AdminPage() {
  const access = useAdmin();
  const [tab, setTab] = useState<Tab>("overview");
  const [version, setVersion] = useState(0);

  // Keep the open tab in the URL hash, so a reload or a shared link lands on it.
  useEffect(() => {
    const fromHash = () => {
      const h = window.location.hash.slice(1);
      if (isTab(h)) setTab(h);
    };
    fromHash();
    window.addEventListener("hashchange", fromHash);
    return () => window.removeEventListener("hashchange", fromHash);
  }, []);

  const open = (t: Tab) => {
    setTab(t);
    history.replaceState(null, "", t === "overview" ? window.location.pathname : `#${t}`);
  };

  const overview = useLoad<AdminOverview>(() => adminApi.overview(), [version], access === "admin");

  if (access !== "admin") return <AccessMessage access={access} />;

  const a = overview.data?.attention;
  const alerts: Partial<Record<Tab, number>> = a
    ? { payments: a.refunds_required + a.payments_failed, payouts: a.payouts_failed + a.payouts_stuck }
    : {};

  return (
    <Page width="xl">
      <header className="relative mb-8 overflow-hidden rounded-3xl border border-line bg-surface px-6 py-8 sm:px-10 sm:py-10">
        <div aria-hidden className="bg-glow absolute inset-0" />
        <div aria-hidden className="bg-grid absolute inset-0" />
        <div className="relative flex flex-wrap items-end justify-between gap-6">
          <div>
            <p className="flex items-center gap-2 text-xs font-bold tracking-widest text-brand-text uppercase">
              <ShieldCheck size={14} />
              Admin console
            </p>
            <h1 className="mt-2 text-3xl font-extrabold tracking-tight sm:text-4xl">Marketplace at a glance</h1>
            <p className="mt-2 max-w-xl text-muted">
              Money held in escrow, orders, payments, payouts and every Xendit notification, in one place.
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            {overview.data && <BooksPill balanced={overview.data.balanced} />}
            <Button variant="secondary" size="sm" onClick={() => setVersion((v) => v + 1)}>
              <RefreshCw size={14} />
              Refresh
            </Button>
          </div>
        </div>
      </header>

      <div className="grid gap-8 lg:grid-cols-[220px_minmax(0,1fr)]">
        <nav
          role="tablist"
          aria-label="Admin sections"
          className="-mx-4 flex gap-1.5 overflow-x-auto px-4 pb-1 [scrollbar-width:none] lg:sticky lg:top-24 lg:mx-0 lg:flex-col lg:self-start lg:overflow-visible lg:px-0"
        >
          {TABS.map((t) => {
            const active = tab === t.id;
            const count = alerts[t.id] ?? 0;
            return (
              <button
                key={t.id}
                role="tab"
                aria-selected={active}
                onClick={() => open(t.id)}
                className={cn(
                  "group flex shrink-0 items-center gap-3 rounded-xl px-3.5 py-2.5 text-sm font-semibold whitespace-nowrap transition-all",
                  active
                    ? "bg-brand text-brand-fg shadow-md shadow-indigo-500/25"
                    : "text-muted hover:bg-surface hover:text-fg hover:shadow-sm",
                )}
              >
                <t.icon size={17} className={active ? "" : "text-faint group-hover:text-brand-text"} />
                <span className="flex-1 text-left">{t.label}</span>
                {count > 0 && (
                  <span
                    className={cn(
                      "grid min-w-5 place-items-center rounded-full px-1.5 text-[11px] font-bold",
                      active ? "bg-white/25 text-white" : "bg-red-500 text-white",
                    )}
                  >
                    {count}
                  </span>
                )}
              </button>
            );
          })}
        </nav>

        <div className="min-w-0">
          {tab === "overview" && <Overview state={overview} onOpen={open} />}
          {tab === "orders" && <Orders version={version} />}
          {tab === "payments" && <Payments version={version} />}
          {tab === "payouts" && <Payouts version={version} />}
          {tab === "webhooks" && <Webhooks version={version} />}
        </div>
      </div>
    </Page>
  );
}

function BooksPill({ balanced }: { balanced: boolean }) {
  return (
    <span
      title={balanced ? "Total debits equal total credits" : "Investigate before moving any money"}
      className={cn(
        "inline-flex h-8 items-center gap-1.5 rounded-full px-3 text-xs font-semibold ring-1 ring-inset",
        balanced
          ? "bg-emerald-50 text-emerald-700 ring-emerald-200 dark:bg-emerald-950/60 dark:text-emerald-300 dark:ring-emerald-900"
          : "bg-red-50 text-red-700 ring-red-200 dark:bg-red-950/60 dark:text-red-300 dark:ring-red-900",
      )}
    >
      <Scale size={14} />
      {balanced ? "Books balanced" : "Books out of balance"}
    </span>
  );
}

/* Data loading ----------------------------------------------------------------- */

type LoadState<T> = { data: T | null; error: string | null };

/** Loads data for a tab, reloading when the filter or the refresh counter changes. */
function useLoad<T>(load: () => Promise<T>, deps: unknown[], enabled = true): LoadState<T> {
  const [state, setState] = useState<LoadState<T>>({ data: null, error: null });
  useEffect(() => {
    if (!enabled) return;
    let live = true;
    load()
      .then((data) => live && setState({ data, error: null }))
      .catch(
        (err) =>
          live && setState({ data: null, error: err instanceof ApiError ? err.message : "Could not reach the API" }),
      );
    return () => {
      live = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [enabled, ...deps]);
  return state;
}

function Skeleton({ className }: { className?: string }) {
  return <div aria-hidden className={cn("animate-pulse rounded-2xl bg-subtle", className)} />;
}

function TableSkeleton() {
  return (
    <div className="space-y-2" aria-label="Loading">
      <Skeleton className="h-11" />
      {[0, 1, 2, 3].map((i) => (
        <Skeleton key={i} className="h-14 opacity-70" />
      ))}
    </div>
  );
}

/* Overview --------------------------------------------------------------------- */

const ACCOUNT: Record<string, { label: string; icon: LucideIcon; tone: Tone; hint: string }> = {
  "platform:escrow": { label: "Held in escrow", icon: Lock, tone: "brand", hint: "Paid, not yet accepted" },
  "sellers (all)": { label: "Owed to sellers", icon: Store, tone: "accent", hint: "Ready to withdraw" },
  "platform:fees": { label: "Fees earned", icon: Coins, tone: "success", hint: "Platform revenue" },
  "platform:payouts_in_transit": { label: "Payouts on their way", icon: Send, tone: "info", hint: "Sent, not confirmed" },
};

const ROLE: Record<string, { icon: LucideIcon; tone: Tone }> = {
  admin: { icon: Shield, tone: "brand" },
  buyer: { icon: ShoppingCart, tone: "info" },
  seller: { icon: Store, tone: "accent" },
};

function Overview({ state, onOpen }: { state: LoadState<AdminOverview>; onOpen: (tab: Tab) => void }) {
  const { data, error } = state;
  if (error) return <Alert tone="danger">{error}</Alert>;
  if (!data)
    return (
      <div className="space-y-6" aria-label="Loading">
        <div className="grid gap-4 xl:grid-cols-5">
          <Skeleton className="h-52 xl:col-span-2" />
          <Skeleton className="h-52 xl:col-span-3" />
        </div>
        <div className="grid gap-4 xl:grid-cols-3">
          <Skeleton className="h-64" />
          <Skeleton className="h-64" />
          <Skeleton className="h-64" />
        </div>
      </div>
    );

  const cash = data.accounts.find((a) => a.code === "platform:cash");
  const parts = data.accounts.filter((a) => a.code !== "platform:cash");
  const partsTotal = parts.reduce((sum, a) => sum + Math.max(a.balance, 0), 0);
  const orderTotal = data.orders.reduce((s, o) => s + o.count, 0);
  const userTotal = data.users.reduce((s, u) => s + u.count, 0);
  const maxOrders = Math.max(1, ...data.orders.map((o) => o.count));

  const attention = [
    {
      n: data.attention.refunds_required,
      title: "Refunds to make",
      text: "Payments arrived after the order was cancelled. Refund the buyer.",
      tab: "payments" as Tab,
      tone: "danger" as Tone,
    },
    {
      n: data.attention.payments_failed,
      title: "Failed payments",
      text: "Provider error or a wrong amount.",
      tab: "payments" as Tab,
      tone: "danger" as Tone,
    },
    {
      n: data.attention.payouts_failed,
      title: "Failed payouts",
      text: "Failed or returned. The money is back in the seller's balance.",
      tab: "payouts" as Tab,
      tone: "danger" as Tone,
    },
    {
      n: data.attention.payouts_stuck,
      title: "Slow payouts",
      text: "Still open after a day.",
      tab: "payouts" as Tab,
      tone: "warning" as Tone,
    },
  ].filter((a) => a.n > 0);

  return (
    <div className="space-y-6">
      <div className="grid gap-4 xl:grid-cols-5">
        {/* GMV */}
        <section className="relative overflow-hidden rounded-3xl bg-gradient-to-br from-indigo-600 via-violet-600 to-fuchsia-600 p-6 text-white shadow-xl shadow-indigo-500/20 xl:col-span-2">
          <div aria-hidden className="bg-stripes absolute inset-0 opacity-30" />
          <div aria-hidden className="absolute -right-10 -bottom-16 size-56 rounded-full bg-white/10 blur-2xl" />
          <div className="relative flex h-full flex-col">
            <div className="flex items-center justify-between">
              <span className="grid size-10 place-items-center rounded-xl bg-white/15 ring-1 ring-white/25">
                <TrendingUp size={20} />
              </span>
              <span className="rounded-full bg-white/15 px-2.5 py-1 text-xs font-semibold ring-1 ring-white/20">
                {orderTotal} {orderTotal === 1 ? "order" : "orders"}
              </span>
            </div>
            <p className="mt-6 text-sm font-medium text-white/80">Paid by buyers (GMV)</p>
            <p className="mt-1 text-4xl font-extrabold tracking-tight tabular-nums sm:text-5xl">
              {formatRupiah(data.gmv)}
            </p>
            <p className="mt-auto pt-4 text-sm text-white/70">Everything buyers have paid through Xendit.</p>
          </div>
        </section>

        {/* Where the cash sits */}
        <section className="rounded-3xl border border-line bg-surface p-6 shadow-sm xl:col-span-3">
          <div className="flex flex-wrap items-start justify-between gap-3">
            <div className="flex items-center gap-3">
              <span className={cn("grid size-10 place-items-center rounded-xl", TONE_TILE.neutral)}>
                <Landmark size={19} />
              </span>
              <div>
                <p className="text-sm font-medium text-muted">Cash at Xendit</p>
                <p className="text-2xl font-extrabold tracking-tight tabular-nums">
                  {formatRupiah(cash?.balance ?? partsTotal)}
                </p>
              </div>
            </div>
            <span className="text-xs font-semibold tracking-wider text-faint uppercase">Where the cash sits</span>
          </div>

          <div className="mt-5 flex h-3 gap-0.5 overflow-hidden rounded-full bg-subtle">
            {partsTotal > 0 &&
              parts.map((p) =>
                p.balance > 0 ? (
                  <div
                    key={p.code}
                    title={`${ACCOUNT[p.code]?.label ?? p.code}: ${formatRupiah(p.balance)}`}
                    className={cn("h-full transition-all", TONE_BAR[ACCOUNT[p.code]?.tone ?? "neutral"])}
                    style={{ width: `${(p.balance / partsTotal) * 100}%` }}
                  />
                ) : null,
              )}
          </div>

          <dl className="mt-5 grid gap-3 sm:grid-cols-2">
            {parts.map((p) => {
              const meta = ACCOUNT[p.code] ?? { label: p.code, icon: Coins, tone: "neutral" as Tone, hint: "" };
              const share = partsTotal > 0 ? Math.round((Math.max(p.balance, 0) / partsTotal) * 100) : 0;
              return (
                <div key={p.code} className="flex items-center gap-3 rounded-2xl border border-line bg-page/40 p-3">
                  <span className={cn("grid size-9 shrink-0 place-items-center rounded-lg", TONE_TILE[meta.tone])}>
                    <meta.icon size={17} />
                  </span>
                  <div className="min-w-0 flex-1">
                    <dt className="flex items-center gap-1.5 text-xs text-muted">
                      <span className={cn("size-1.5 rounded-full", TONE_BAR[meta.tone])} />
                      {meta.label}
                    </dt>
                    <dd className="truncate font-bold tabular-nums">{formatRupiah(p.balance)}</dd>
                  </div>
                  <span className="text-xs font-semibold text-faint tabular-nums">{share}%</span>
                </div>
              );
            })}
          </dl>
        </section>
      </div>

      <div className="grid gap-4 xl:grid-cols-3">
        {/* Needs attention */}
        <Panel title="Needs attention" icon={TriangleAlert} tone={attention.length ? "warning" : "success"}>
          {attention.length === 0 ? (
            <div className="flex flex-col items-center py-8 text-center">
              <span className="grid size-14 place-items-center rounded-full bg-emerald-50 text-emerald-600 dark:bg-emerald-950/60 dark:text-emerald-300">
                <CircleCheck size={28} />
              </span>
              <p className="mt-3 font-semibold">All clear</p>
              <p className="text-sm text-muted">No payment or payout needs you right now.</p>
            </div>
          ) : (
            <ul className="space-y-2">
              {attention.map((a) => (
                <li key={a.title}>
                  <button
                    onClick={() => onOpen(a.tab)}
                    className="group flex w-full items-center gap-3 rounded-2xl border border-line p-3 text-left transition-colors hover:border-line-strong hover:bg-subtle"
                  >
                    <span
                      className={cn(
                        "grid size-10 shrink-0 place-items-center rounded-xl text-lg font-extrabold tabular-nums",
                        TONE_TILE[a.tone],
                      )}
                    >
                      {a.n}
                    </span>
                    <span className="min-w-0 flex-1">
                      <span className="block text-sm font-semibold">{a.title}</span>
                      <span className="block text-xs text-muted">{a.text}</span>
                    </span>
                    <ChevronRight size={16} className="text-faint transition-transform group-hover:translate-x-0.5" />
                  </button>
                </li>
              ))}
            </ul>
          )}
        </Panel>

        {/* Orders by status */}
        <Panel
          title="Orders by status"
          icon={ShoppingBag}
          tone="brand"
          action={
            <button onClick={() => onOpen("orders")} className="text-xs font-semibold text-brand-text hover:underline">
              View all
            </button>
          }
        >
          {data.orders.length === 0 ? (
            <p className="py-8 text-center text-sm text-muted">No orders yet.</p>
          ) : (
            <ul className="space-y-3.5">
              {data.orders.map((o) => {
                const s = ORDER_STATUS[o.key] ?? { label: o.key, tone: "neutral" as Tone };
                return (
                  <li key={o.key}>
                    <div className="mb-1.5 flex items-center justify-between text-sm">
                      <span className="text-muted">{s.label}</span>
                      <span className="font-bold tabular-nums">{o.count}</span>
                    </div>
                    <div className="h-2 overflow-hidden rounded-full bg-subtle">
                      <div
                        className={cn("h-full rounded-full", TONE_BAR[s.tone])}
                        style={{ width: `${Math.max(6, (o.count / maxOrders) * 100)}%` }}
                      />
                    </div>
                  </li>
                );
              })}
            </ul>
          )}
        </Panel>

        {/* Users */}
        <Panel title="Users" icon={Users} tone="accent">
          <p className="text-3xl font-extrabold tracking-tight tabular-nums">{userTotal}</p>
          <p className="text-sm text-muted">registered accounts</p>
          <div className="mt-4 flex h-2.5 gap-0.5 overflow-hidden rounded-full bg-subtle">
            {userTotal > 0 &&
              data.users.map((u) => (
                <div
                  key={u.key}
                  className={cn("h-full", TONE_BAR[ROLE[u.key]?.tone ?? "neutral"])}
                  style={{ width: `${(u.count / userTotal) * 100}%` }}
                />
              ))}
          </div>
          <ul className="mt-4 space-y-2">
            {data.users.map((u) => {
              const r = ROLE[u.key] ?? { icon: Users, tone: "neutral" as Tone };
              return (
                <li key={u.key} className="flex items-center gap-3 text-sm">
                  <span className={cn("grid size-8 place-items-center rounded-lg", TONE_TILE[r.tone])}>
                    <r.icon size={15} />
                  </span>
                  <span className="flex-1">{humanize(u.key)}</span>
                  <span className="font-bold tabular-nums">{u.count}</span>
                </li>
              );
            })}
          </ul>
        </Panel>
      </div>
    </div>
  );
}

function Panel({
  title,
  icon: Icon,
  tone,
  action,
  children,
}: {
  title: string;
  icon: LucideIcon;
  tone: Tone;
  action?: ReactNode;
  children: ReactNode;
}) {
  return (
    <section className="rounded-3xl border border-line bg-surface p-5 shadow-sm">
      <div className="mb-4 flex items-center gap-2.5">
        <span className={cn("grid size-8 place-items-center rounded-lg", TONE_TILE[tone])}>
          <Icon size={16} />
        </span>
        <h2 className="flex-1 font-semibold">{title}</h2>
        {action}
      </div>
      {children}
    </section>
  );
}

/* Lists ------------------------------------------------------------------------ */

function Toolbar({
  title,
  count,
  noun,
  value,
  onChange,
  options,
}: {
  title: string;
  count: number | null;
  noun: string;
  value: string;
  onChange: (v: string) => void;
  options: { value: string; label: string }[];
}) {
  const all = [{ value: "", label: "All" }, ...options];
  return (
    <div className="mb-4 space-y-3">
      <div className="flex items-baseline justify-between gap-3">
        <h2 className="text-xl font-bold tracking-tight">{title}</h2>
        {count !== null && (
          <span className="text-sm text-muted tabular-nums">
            {count} {count === 1 ? noun : `${noun}s`}
          </span>
        )}
      </div>
      <div role="radiogroup" aria-label="Filter" className="-mx-1 flex gap-1.5 overflow-x-auto px-1 pb-1 [scrollbar-width:none]">
        {all.map((o) => {
          const active = value === o.value;
          return (
            <button
              key={o.value || "all"}
              role="radio"
              aria-checked={active}
              onClick={() => onChange(o.value)}
              className={cn(
                "shrink-0 rounded-full px-3.5 py-1.5 text-xs font-semibold whitespace-nowrap ring-1 transition-colors ring-inset",
                active
                  ? "bg-brand text-brand-fg ring-brand"
                  : "bg-surface text-muted ring-line hover:text-fg hover:ring-line-strong",
              )}
            >
              {o.label}
            </button>
          );
        })}
      </div>
    </div>
  );
}

function Avatar({ name, sub }: { name: string; sub?: string }) {
  return (
    <span className="flex items-center gap-2.5">
      <span className="grid size-7 shrink-0 place-items-center rounded-full bg-gradient-to-br from-indigo-500 to-fuchsia-500 text-xs font-bold text-white">
        {name.slice(0, 1).toUpperCase()}
      </span>
      <span className="min-w-0">
        <span className="block truncate">{name}</span>
        {sub && <span className="block truncate text-xs text-muted">{sub}</span>}
      </span>
    </span>
  );
}

function Mono({ children }: { children: ReactNode }) {
  return (
    <span className="inline-block max-w-56 truncate rounded-md bg-subtle px-1.5 py-0.5 align-middle font-mono text-xs text-muted">
      {children}
    </span>
  );
}

function Table({ empty, children }: { empty: boolean; children: ReactNode }) {
  if (empty) return <EmptyState title="Nothing here" description="Try a different filter." />;
  return (
    <div className="overflow-x-auto rounded-2xl border border-line bg-surface shadow-sm">
      <table className={tableClass}>{children}</table>
    </div>
  );
}

function Orders({ version }: { version: number }) {
  const [status, setStatus] = useState("");
  const { data, error } = useLoad(() => adminApi.orders(status), [status, version]);
  return (
    <section>
      <Toolbar
        title="Orders"
        noun="order"
        count={data?.items.length ?? null}
        value={status}
        onChange={setStatus}
        options={Object.entries(ORDER_STATUS).map(([value, s]) => ({ value, label: s.label }))}
      />
      {error ? (
        <Alert tone="danger">{error}</Alert>
      ) : !data ? (
        <TableSkeleton />
      ) : (
        <Table empty={data.items.length === 0}>
          <thead>
            <tr>
              <th>Order</th>
              <th>Buyer</th>
              <th>Seller</th>
              <th className="text-right">Amount</th>
              <th>Status</th>
              <th>Updated</th>
            </tr>
          </thead>
          <tbody>
            {data.items.map((o: AdminOrder) => (
              <tr key={o.id} className={rowClass}>
                <td className="min-w-56">
                  <Link href={`/admin/orders/${o.id}`} className={linkClass}>
                    {o.title}
                  </Link>
                  <span className="block font-mono text-[11px] text-faint">#{o.id.slice(0, 8)}</span>
                </td>
                <td>
                  <Avatar name={o.buyer_name} />
                </td>
                <td>
                  <Avatar name={o.seller_name} />
                </td>
                <td className="text-right font-bold whitespace-nowrap tabular-nums">{formatRupiah(o.amount)}</td>
                <td>
                  <StatusBadge status={o.status} />
                </td>
                <td className="whitespace-nowrap text-muted">{formatDateTime(o.updated_at)}</td>
              </tr>
            ))}
          </tbody>
        </Table>
      )}
    </section>
  );
}

function Payments({ version }: { version: number }) {
  const [status, setStatus] = useState("");
  const { data, error } = useLoad(() => adminApi.payments(status), [status, version]);
  return (
    <section>
      <Toolbar
        title="Payments"
        noun="payment"
        count={data?.items.length ?? null}
        value={status}
        onChange={setStatus}
        options={Object.keys(PAYMENT_TONE).map((value) => ({ value, label: humanize(value) }))}
      />
      {error ? (
        <Alert tone="danger">{error}</Alert>
      ) : !data ? (
        <TableSkeleton />
      ) : (
        <Table empty={data.items.length === 0}>
          <thead>
            <tr>
              <th>Order</th>
              <th className="text-right">Amount</th>
              <th>Status</th>
              <th>Method</th>
              <th>Xendit invoice</th>
              <th>Created</th>
            </tr>
          </thead>
          <tbody>
            {data.items.map((p: AdminPayment) => (
              <tr key={p.id} className={rowClass}>
                <td className="min-w-56">
                  <Link href={`/admin/orders/${p.order_id}`} className={linkClass}>
                    {p.order_title}
                  </Link>
                </td>
                <td className="text-right font-bold whitespace-nowrap tabular-nums">{formatRupiah(p.amount)}</td>
                <td>
                  <Badge tone={PAYMENT_TONE[p.status] ?? "neutral"} dot>
                    {humanize(p.status)}
                  </Badge>
                  {p.failure_reason && <span className="mt-1 block text-xs text-muted">{p.failure_reason}</span>}
                </td>
                <td>
                  {p.payment_method ? (
                    <span className="inline-flex items-center gap-1.5 text-sm">
                      <CreditCard size={14} className="text-faint" />
                      {humanize(p.payment_method.toLowerCase())}
                    </span>
                  ) : (
                    <span className="text-faint">—</span>
                  )}
                </td>
                <td>{p.provider_ref ? <Mono>{p.provider_ref}</Mono> : <span className="text-faint">—</span>}</td>
                <td className="whitespace-nowrap text-muted">{formatDateTime(p.created_at)}</td>
              </tr>
            ))}
          </tbody>
        </Table>
      )}
    </section>
  );
}

function Payouts({ version }: { version: number }) {
  const [status, setStatus] = useState("");
  const { data, error } = useLoad(() => adminApi.payouts(status), [status, version]);
  return (
    <section>
      <Toolbar
        title="Payouts"
        noun="payout"
        count={data?.items.length ?? null}
        value={status}
        onChange={setStatus}
        options={Object.keys(PAYOUT_TONE).map((value) => ({ value, label: humanize(value) }))}
      />
      {error ? (
        <Alert tone="danger">{error}</Alert>
      ) : !data ? (
        <TableSkeleton />
      ) : (
        <Table empty={data.items.length === 0}>
          <thead>
            <tr>
              <th>Seller</th>
              <th className="text-right">Amount</th>
              <th>To</th>
              <th>Status</th>
              <th>Xendit payout</th>
              <th>Created</th>
            </tr>
          </thead>
          <tbody>
            {data.items.map((p: AdminPayout) => (
              <tr key={p.id} className={rowClass}>
                <td className="min-w-48">
                  <Avatar name={p.seller_name} sub={p.seller_email} />
                </td>
                <td className="text-right font-bold whitespace-nowrap tabular-nums">{formatRupiah(p.amount)}</td>
                <td className="whitespace-nowrap">
                  <span className="inline-flex items-center gap-1.5">
                    <Landmark size={14} className="text-faint" />
                    <span className="font-semibold">{p.channel_code.replace("ID_", "")}</span>
                    <span className="font-mono text-xs text-muted">{p.account_number}</span>
                  </span>
                  <span className="block text-xs text-muted">{p.account_holder_name}</span>
                </td>
                <td>
                  <Badge tone={PAYOUT_TONE[p.status] ?? "neutral"} dot>
                    {humanize(p.status)}
                  </Badge>
                  {p.failure_code && <span className="mt-1 block text-xs text-muted">{p.failure_code}</span>}
                </td>
                <td>{p.provider_ref ? <Mono>{p.provider_ref}</Mono> : <span className="text-faint">—</span>}</td>
                <td className="whitespace-nowrap text-muted">{formatDateTime(p.created_at)}</td>
              </tr>
            ))}
          </tbody>
        </Table>
      )}
    </section>
  );
}

/* Webhooks --------------------------------------------------------------------- */

const WEBHOOKS = [
  {
    kind: "invoice" as const,
    setting: "Invoices paid",
    icon: Receipt,
    url: `${API_URL}/api/webhooks/xendit/invoice`,
    why: "Marks an order as paid the moment the buyer pays.",
  },
  {
    kind: "payout" as const,
    setting: "Payouts (disbursement status)",
    icon: Send,
    url: `${API_URL}/api/webhooks/xendit/payout`,
    why: "Tells the API a payout succeeded or failed; it then confirms with Xendit.",
  },
];

const SOURCE: Record<ProviderEvent["source"], { label: string; icon: LucideIcon }> = {
  webhook: { label: "Webhook", icon: Webhook },
  status_check: { label: "Status check", icon: RefreshCw },
  create: { label: "Created", icon: Plus },
};

const KIND: Record<string, { icon: LucideIcon; tone: Tone }> = {
  invoice: { icon: Receipt, tone: "brand" },
  payout: { icon: Send, tone: "accent" },
};

const SETUP_STEPS: ReactNode[] = [
  <>
    In the Xendit dashboard, open <strong>Settings → Webhooks</strong> in the mode that matches the API key (test or
    live).
  </>,
  <>
    Paste each URL above into its setting and press <strong>Test and save</strong>.
  </>,
  <>
    The verification token there must equal the API&apos;s <code className="text-fg">XENDIT_CALLBACK_TOKEN</code>.
    Deliveries with any other token are refused with 401.
  </>,
];

function Webhooks({ version }: { version: number }) {
  const [source, setSource] = useState("");
  const { data, error } = useLoad(() => adminApi.webhooks(source), [source, version]);
  return (
    <div className="space-y-10">
      <section>
        <h2 className="text-xl font-bold tracking-tight">Xendit webhook URLs</h2>
        <p className="mt-1 mb-5 text-sm text-muted">
          Webhooks are the fast path. Without them the API still checks Xendit every minute, and the payment return
          page checks at once.
        </p>

        <div className="grid gap-4 xl:grid-cols-2">
          {WEBHOOKS.map((w) => {
            const last = data?.last_webhook[w.kind];
            return (
              <div key={w.kind} className="rounded-3xl border border-line bg-surface p-5 shadow-sm">
                <div className="mb-4 flex items-start gap-3">
                  <span className={cn("grid size-10 shrink-0 place-items-center rounded-xl", TONE_TILE.brand)}>
                    <w.icon size={18} />
                  </span>
                  <div className="min-w-0 flex-1">
                    <p className="font-semibold">{w.setting}</p>
                    <p className="text-xs text-muted">{w.why}</p>
                  </div>
                </div>
                <CopyField value={w.url} />
                <div className="mt-3">
                  {!data ? (
                    <span className="text-xs text-faint">Checking…</span>
                  ) : last ? (
                    <Badge tone="success" dot>
                      Last received {formatDateTime(last)}
                    </Badge>
                  ) : (
                    <Badge tone="warning" dot>
                      No webhook received yet
                    </Badge>
                  )}
                </div>
              </div>
            );
          })}
        </div>

        <ol className="mt-4 grid gap-3 rounded-3xl border border-dashed border-line-strong bg-surface/50 p-5 md:grid-cols-3">
          {SETUP_STEPS.map((step, i) => (
            <li key={i} className="flex gap-3 text-sm text-muted">
              <span className="grid size-6 shrink-0 place-items-center rounded-full bg-brand text-xs font-bold text-brand-fg">
                {i + 1}
              </span>
              <span>{step}</span>
            </li>
          ))}
        </ol>
      </section>

      <section>
        <Toolbar
          title="Recent notifications"
          noun="event"
          count={data?.items.length ?? null}
          value={source}
          onChange={setSource}
          options={Object.entries(SOURCE).map(([value, s]) => ({ value, label: s.label }))}
        />
        <p className="-mt-1 mb-4 text-sm text-muted">
          Every status Xendit reported, by webhook or by the API&apos;s own status check. A repeated delivery of the
          same status is stored once. Xendit&apos;s test delivery shows up as an invoice with no order.
        </p>
        {error ? (
          <Alert tone="danger">{error}</Alert>
        ) : !data ? (
          <TableSkeleton />
        ) : (
          <Table empty={data.items.length === 0}>
            <thead>
              <tr>
                <th>Received</th>
                <th>Kind</th>
                <th>Xendit reference</th>
                <th>Status</th>
                <th>Source</th>
              </tr>
            </thead>
            <tbody>
              {data.items.map((e, i) => {
                const k = KIND[e.kind] ?? { icon: Receipt, tone: "neutral" as Tone };
                const s = SOURCE[e.source] ?? { label: e.source, icon: Plus };
                return (
                  <tr key={`${e.kind}-${e.reference}-${e.status}-${i}`} className={rowClass}>
                    <td className="whitespace-nowrap text-muted">{formatDateTime(e.received_at)}</td>
                    <td>
                      <span className="inline-flex items-center gap-2 font-medium">
                        <span className={cn("grid size-7 place-items-center rounded-lg", TONE_TILE[k.tone])}>
                          <k.icon size={14} />
                        </span>
                        {humanize(e.kind)}
                      </span>
                    </td>
                    <td>
                      {e.order_id ? (
                        <Link href={`/admin/orders/${e.order_id}`} className="hover:opacity-80">
                          <Mono>{e.reference}</Mono>
                        </Link>
                      ) : (
                        <Mono>{e.reference}</Mono>
                      )}
                    </td>
                    <td>
                      <Badge tone={providerTone(e.status)} dot>
                        {humanize(e.status.toLowerCase())}
                      </Badge>
                    </td>
                    <td>
                      <span className="inline-flex items-center gap-1.5 text-muted">
                        <s.icon size={14} />
                        {s.label}
                      </span>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </Table>
        )}
      </section>
    </div>
  );
}

function CopyField({ value }: { value: string }) {
  const [copied, setCopied] = useState(false);
  async function copy() {
    try {
      await navigator.clipboard.writeText(value);
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    } catch {
      // Clipboard blocked: the text is selectable anyway.
    }
  }
  return (
    <div className="flex items-center gap-1 rounded-xl border border-line-strong bg-subtle p-1 pl-3 focus-within:border-brand focus-within:ring-4 focus-within:ring-ring">
      <input
        readOnly
        value={value}
        onFocus={(e) => e.currentTarget.select()}
        className="h-8 min-w-0 flex-1 bg-transparent font-mono text-xs outline-none"
        aria-label="Webhook URL"
      />
      <button
        type="button"
        onClick={copy}
        className={cn(
          "inline-flex h-8 items-center gap-1.5 rounded-lg px-3 text-xs font-semibold transition-colors",
          copied ? "bg-emerald-500 text-white" : "bg-surface text-fg shadow-sm hover:bg-brand hover:text-brand-fg",
        )}
      >
        {copied ? <Check size={14} /> : <Copy size={14} />}
        {copied ? "Copied" : "Copy"}
      </button>
    </div>
  );
}
