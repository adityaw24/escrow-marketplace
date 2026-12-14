"use client";

import Link from "next/link";
import { useEffect, useState } from "react";

import { selectClass as baseSelect } from "@/components/form";
import { CopyIcon } from "@/components/icons";
import { StatusBadge } from "@/components/status-badge";
import {
  Alert,
  Badge,
  Button,
  Card,
  cn,
  EmptyState,
  Loading as Spinning,
  Page,
  PageHeader,
  Stat,
  type Tone,
} from "@/components/ui";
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

const TABS: { id: Tab; label: string }[] = [
  { id: "overview", label: "Overview" },
  { id: "orders", label: "Orders" },
  { id: "payments", label: "Payments" },
  { id: "payouts", label: "Payouts" },
  { id: "webhooks", label: "Webhooks" },
];

const ACCOUNT_LABEL: Record<string, string> = {
  "platform:cash": "Cash at Xendit",
  "platform:escrow": "Held in escrow",
  "platform:fees": "Fees earned",
  "platform:payouts_in_transit": "Payouts on their way",
  "sellers (all)": "Owed to sellers",
};

const tableClass =
  "w-full text-left text-sm [&_td]:px-4 [&_td]:py-3 [&_td]:align-top [&_th]:px-4 [&_th]:py-2.5 [&_th]:text-xs " +
  "[&_th]:font-semibold [&_th]:tracking-wide [&_th]:text-muted [&_th]:uppercase [&_thead]:bg-subtle";
const selectClass = cn(baseSelect, "h-9 w-auto");

const rowClass = "border-t border-line transition-colors hover:bg-subtle/60";
const linkClass = "font-semibold hover:text-brand-text hover:underline";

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

export default function AdminPage() {
  const access = useAdmin();
  const [tab, setTab] = useState<Tab>("overview");

  if (access !== "admin") return <AccessMessage access={access} />;

  return (
    <Page width="xl">
      <PageHeader title="Admin" description="Balances, orders, payments, payouts and Xendit webhooks." />
      <nav
        className="mb-8 flex gap-1 overflow-x-auto rounded-xl border border-line bg-surface p-1 shadow-sm"
        role="tablist"
      >
        {TABS.map((t) => (
          <button
            key={t.id}
            role="tab"
            aria-selected={tab === t.id}
            onClick={() => setTab(t.id)}
            className={cn(
              "rounded-lg px-4 py-2 text-sm font-semibold whitespace-nowrap transition-colors",
              tab === t.id ? "bg-brand-soft text-brand-text" : "text-muted hover:bg-subtle hover:text-fg",
            )}
          >
            {t.label}
          </button>
        ))}
      </nav>
      {tab === "overview" && <Overview onOpen={setTab} />}
      {tab === "orders" && <Orders />}
      {tab === "payments" && <Payments />}
      {tab === "payouts" && <Payouts />}
      {tab === "webhooks" && <Webhooks />}
    </Page>
  );
}

/** Loads data for a tab, reloading when the filter changes. */
function useLoad<T>(load: () => Promise<T>, deps: unknown[]): { data: T | null; error: string | null } {
  const [state, setState] = useState<{ data: T | null; error: string | null }>({ data: null, error: null });
  useEffect(() => {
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
  }, deps);
  return state;
}

function Loading({ error }: { error: string | null }) {
  return error ? <Alert tone="danger">{error}</Alert> : <Spinning />;
}

function Overview({ onOpen }: { onOpen: (tab: Tab) => void }) {
  const { data, error } = useLoad<AdminOverview>(() => adminApi.overview(), []);
  if (!data) return <Loading error={error} />;

  const attention = [
    {
      n: data.attention.refunds_required,
      text: "payments arrived after the order was cancelled: refund the buyer",
      tab: "payments" as Tab,
    },
    {
      n: data.attention.payments_failed,
      text: "payments failed (provider error or wrong amount)",
      tab: "payments" as Tab,
    },
    {
      n: data.attention.payouts_failed,
      text: "payouts failed or were returned; the money is back in the seller's balance",
      tab: "payouts" as Tab,
    },
    { n: data.attention.payouts_stuck, text: "payouts still open after a day", tab: "payouts" as Tab },
  ].filter((a) => a.n > 0);

  return (
    <div className="space-y-8">
      <dl className="grid grid-cols-2 gap-3 md:grid-cols-4">
        <Stat label="Paid by buyers (GMV)" value={formatRupiah(data.gmv)} emphasis />
        {data.accounts.map((a) => (
          <Stat key={a.code} label={ACCOUNT_LABEL[a.code] ?? a.code} value={formatRupiah(a.balance)} />
        ))}
      </dl>

      <Alert tone={data.balanced ? "success" : "danger"}>
        {data.balanced
          ? "The books balance: total debits equal total credits."
          : "The books do not balance. Investigate before moving any money."}
      </Alert>

      <Card as="section" className="p-5">
        <h2 className="mb-3 font-semibold">Needs attention</h2>
        {attention.length === 0 ? (
          <p className="text-sm text-muted">Nothing right now.</p>
        ) : (
          <ul className="space-y-2 text-sm">
            {attention.map((a) => (
              <li key={a.text}>
                <button
                  onClick={() => onOpen(a.tab)}
                  className="flex items-start gap-2 text-left hover:text-brand-text"
                >
                  <Badge tone="warning">{a.n}</Badge>
                  <span className="hover:underline">{a.text}</span>
                </button>
              </li>
            ))}
          </ul>
        )}
      </Card>

      <div className="grid gap-6 md:grid-cols-2">
        <Counts
          title="Orders"
          rows={data.orders.map((o) => ({ label: ORDER_STATUS[o.key]?.label ?? o.key, count: o.count }))}
        />
        <Counts title="Users" rows={data.users.map((u) => ({ label: u.key, count: u.count }))} />
      </div>
    </div>
  );
}

function Counts({ title, rows }: { title: string; rows: { label: string; count: number }[] }) {
  return (
    <Card as="section" className="overflow-hidden">
      <h2 className="px-4 pt-4 pb-2 font-semibold">{title}</h2>
      <table className={tableClass}>
        <tbody>
          {rows.map((r) => (
            <tr key={r.label} className={rowClass}>
              <td className="first-letter:uppercase">{r.label}</td>
              <td className="text-right font-semibold tabular-nums">{r.count}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </Card>
  );
}

function StatusFilter({
  value,
  onChange,
  options,
}: {
  value: string;
  onChange: (v: string) => void;
  options: string[];
}) {
  return (
    <label className="mb-4 flex items-center gap-2 text-sm font-medium text-muted">
      Status
      <select value={value} onChange={(e) => onChange(e.target.value)} className={selectClass}>
        <option value="">All</option>
        {options.map((o) => (
          <option key={o} value={o}>
            {o.replaceAll("_", " ")}
          </option>
        ))}
      </select>
    </label>
  );
}

function Orders() {
  const [status, setStatus] = useState("");
  const { data, error } = useLoad(() => adminApi.orders(status), [status]);
  return (
    <section>
      <StatusFilter value={status} onChange={setStatus} options={Object.keys(ORDER_STATUS)} />
      {!data ? (
        <Loading error={error} />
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
                <td>
                  <Link href={`/admin/orders/${o.id}`} className={linkClass}>
                    {o.title}
                  </Link>
                </td>
                <td>{o.buyer_name}</td>
                <td>{o.seller_name}</td>
                <td className="text-right font-semibold tabular-nums">{formatRupiah(o.amount)}</td>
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

function Payments() {
  const [status, setStatus] = useState("");
  const { data, error } = useLoad(() => adminApi.payments(status), [status]);
  return (
    <section>
      <StatusFilter
        value={status}
        onChange={setStatus}
        options={["pending", "paid", "expired", "failed", "refund_required"]}
      />
      {!data ? (
        <Loading error={error} />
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
                <td>
                  <Link href={`/admin/orders/${p.order_id}`} className={linkClass}>
                    {p.order_title}
                  </Link>
                </td>
                <td className="text-right font-semibold tabular-nums">{formatRupiah(p.amount)}</td>
                <td>
                  <Badge tone={PAYMENT_TONE[p.status] ?? "neutral"}>{p.status.replaceAll("_", " ")}</Badge>
                  {p.failure_reason && <span className="mt-1 block text-xs text-muted">{p.failure_reason}</span>}
                </td>
                <td>{p.payment_method ?? "—"}</td>
                <td className="font-mono text-xs">{p.provider_ref ?? "—"}</td>
                <td className="whitespace-nowrap text-muted">{formatDateTime(p.created_at)}</td>
              </tr>
            ))}
          </tbody>
        </Table>
      )}
    </section>
  );
}

function Payouts() {
  const [status, setStatus] = useState("");
  const { data, error } = useLoad(() => adminApi.payouts(status), [status]);
  return (
    <section>
      <StatusFilter
        value={status}
        onChange={setStatus}
        options={["pending", "processing", "succeeded", "failed", "reversed"]}
      />
      {!data ? (
        <Loading error={error} />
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
                <td>
                  {p.seller_name}
                  <span className="block text-xs text-muted">{p.seller_email}</span>
                </td>
                <td className="text-right font-semibold tabular-nums">{formatRupiah(p.amount)}</td>
                <td>
                  {p.channel_code.replace("ID_", "")} {p.account_number}
                  <span className="block text-xs text-muted">{p.account_holder_name}</span>
                </td>
                <td>
                  <Badge tone={PAYOUT_TONE[p.status] ?? "neutral"}>{p.status}</Badge>
                  {p.failure_code && <span className="mt-1 block text-xs text-muted">{p.failure_code}</span>}
                </td>
                <td className="font-mono text-xs">{p.provider_ref ?? "—"}</td>
                <td className="whitespace-nowrap text-muted">{formatDateTime(p.created_at)}</td>
              </tr>
            ))}
          </tbody>
        </Table>
      )}
    </section>
  );
}

const WEBHOOKS = [
  {
    kind: "invoice" as const,
    setting: "Invoices paid",
    url: `${API_URL}/api/webhooks/xendit/invoice`,
    why: "Marks an order as paid the moment the buyer pays.",
  },
  {
    kind: "payout" as const,
    setting: "Payouts (disbursement status)",
    url: `${API_URL}/api/webhooks/xendit/payout`,
    why: "Tells the API a payout succeeded or failed; it then confirms with Xendit.",
  },
];

const SOURCE_LABEL: Record<ProviderEvent["source"], string> = {
  webhook: "Webhook",
  status_check: "Status check",
  create: "Created",
};

function Webhooks() {
  const [source, setSource] = useState("");
  const { data, error } = useLoad(() => adminApi.webhooks(source), [source]);
  return (
    <div className="space-y-8">
      <section>
        <h2 className="mb-1 font-semibold">Xendit webhook URLs</h2>
        <p className="mb-4 text-sm text-muted">
          In the Xendit dashboard, open <strong>Settings → Webhooks</strong> (test or live mode, matching the API key),
          paste each URL, and press <strong>Test and save</strong>. The verification token shown there must equal the
          API&apos;s <code>XENDIT_CALLBACK_TOKEN</code>; deliveries with any other token are refused with 401. Without
          webhooks the API still checks Xendit every minute, and the payment return page checks at once, so they are the
          fast path, not the only one.
        </p>
        <ul className="space-y-3">
          {WEBHOOKS.map((w) => {
            const last = data?.last_webhook[w.kind];
            return (
              <li key={w.kind} className="rounded-2xl border border-line bg-surface p-5 shadow-sm">
                <div className="mb-2 flex flex-wrap items-baseline justify-between gap-2">
                  <span className="text-sm font-semibold">{w.setting}</span>
                  {!data ? (
                    <span className="text-xs text-muted">…</span>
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
                <CopyField value={w.url} />
                <p className="mt-2 text-xs text-muted">{w.why}</p>
              </li>
            );
          })}
        </ul>
      </section>

      <section>
        <h2 className="mb-1 font-semibold">Recent notifications</h2>
        <p className="mb-4 text-sm text-muted">
          Every status Xendit reported, by webhook or by the API&apos;s own status check. A repeated delivery of the
          same status is stored once. Xendit&apos;s test delivery shows up as an invoice with no order.
        </p>
        <label className="mb-4 flex items-center gap-2 text-sm font-medium text-muted">
          Source
          <select value={source} onChange={(e) => setSource(e.target.value)} className={selectClass}>
            <option value="">All</option>
            {Object.entries(SOURCE_LABEL).map(([value, label]) => (
              <option key={value} value={value}>
                {label}
              </option>
            ))}
          </select>
        </label>
        {!data ? (
          <Loading error={error} />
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
              {data.items.map((e, i) => (
                <tr key={`${e.kind}-${e.reference}-${e.status}-${i}`} className={rowClass}>
                  <td className="whitespace-nowrap text-muted">{formatDateTime(e.received_at)}</td>
                  <td className="capitalize">{e.kind}</td>
                  <td className="font-mono text-xs">
                    {e.order_id ? (
                      <Link href={`/admin/orders/${e.order_id}`} className={linkClass}>
                        {e.reference}
                      </Link>
                    ) : (
                      e.reference
                    )}
                  </td>
                  <td>{e.status}</td>
                  <td>{SOURCE_LABEL[e.source] ?? e.source}</td>
                </tr>
              ))}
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
    <div className="flex gap-2">
      <input
        readOnly
        value={value}
        onFocus={(e) => e.currentTarget.select()}
        className="h-8 min-w-0 flex-1 rounded-lg border border-line-strong bg-subtle px-3 font-mono text-xs focus:border-brand focus:ring-4 focus:ring-ring focus:outline-none"
        aria-label="Webhook URL"
      />
      <Button variant="secondary" size="sm" onClick={copy}>
        <CopyIcon size={14} />
        {copied ? "Copied" : "Copy"}
      </Button>
    </div>
  );
}

function Table({ empty, children }: { empty: boolean; children: React.ReactNode }) {
  if (empty) return <EmptyState title="Nothing here" description="Try a different filter." />;
  return (
    <div className="overflow-x-auto rounded-2xl border border-line bg-surface shadow-sm">
      <table className={tableClass}>{children}</table>
    </div>
  );
}
