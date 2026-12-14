"use client";

import Link from "next/link";
import { useEffect, useState } from "react";

import { StatusBadge } from "@/components/status-badge";
import { adminApi, ApiError, type AdminOrderDetail } from "@/lib/api";
import { EVENT_LABEL, formatDateTime, formatRupiah } from "@/lib/format";

import { AccessMessage, useAdmin } from "../../use-admin";

/** Everything about one order, read-only: what an admin needs to settle a dispute. */
export function AdminOrderView({ id }: { id: string }) {
  const access = useAdmin();
  const [detail, setDetail] = useState<AdminOrderDetail | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (access !== "admin") return;
    adminApi
      .order(id)
      .then(setDetail)
      .catch((err) => setError(err instanceof ApiError ? err.message : "Could not reach the API"));
  }, [access, id]);

  if (access !== "admin") return <AccessMessage access={access} />;
  if (error) return <p className="text-red-600">{error}</p>;
  if (!detail) return <p className="text-sm opacity-60">Loading…</p>;

  const { order, events, messages } = detail;
  const party = (userId: string) => (userId === order.buyer_id ? "buyer" : "seller");

  return (
    <div className="space-y-8">
      <div>
        <Link href="/admin" className="mb-4 inline-block text-sm opacity-70 hover:opacity-100">
          ← Admin
        </Link>
        <div className="mb-2">
          <StatusBadge status={order.status} />
        </div>
        <h1 className="text-2xl font-semibold">{order.title}</h1>
        <p className="text-sm opacity-60">
          {formatRupiah(order.amount)} · fee {formatRupiah(order.platform_fee)} · ordered {formatDateTime(order.created_at)}
        </p>
        <p className="mt-1 font-mono text-xs opacity-50">{order.id}</p>
      </div>

      {order.requirements && (
        <section className="rounded-xl border border-black/10 p-4 dark:border-white/15">
          <p className="mb-1 text-xs font-medium uppercase tracking-wide opacity-60">Buyer requirements</p>
          <p className="whitespace-pre-line text-sm">{order.requirements}</p>
        </section>
      )}

      <section>
        <h2 className="mb-3 font-medium">History</h2>
        <ol className="space-y-3 border-l border-black/10 pl-5 text-sm dark:border-white/15">
          {events.map((e, i) => (
            <li key={i}>
              <span className="font-medium">{e.actor_name ?? "System"}</span> {EVENT_LABEL[e.action] ?? e.action}
              <span className="opacity-60"> · {formatDateTime(e.created_at)}</span>
              {e.note && <p className="mt-1 whitespace-pre-line rounded-md bg-black/[0.03] p-2 dark:bg-white/[0.05]">{e.note}</p>}
            </li>
          ))}
        </ol>
      </section>

      <section>
        <h2 className="mb-3 font-medium">Messages</h2>
        {messages.length === 0 ? (
          <p className="text-sm opacity-60">No messages.</p>
        ) : (
          <ul className="space-y-2 text-sm">
            {messages.map((m) => (
              <li key={m.id} className="rounded-md border border-black/10 p-2 dark:border-white/15">
                <p className="text-xs opacity-60">
                  {m.sender_name} ({party(m.sender_id)}) · {formatDateTime(m.created_at)}
                </p>
                <p className="whitespace-pre-line">{m.body}</p>
              </li>
            ))}
          </ul>
        )}
      </section>
    </div>
  );
}
