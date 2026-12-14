"use client";

import { useEffect, useState } from "react";

import { StatusBadge } from "@/components/status-badge";
import { Alert, Badge, Card, Loading, PageHeader } from "@/components/ui";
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
  if (error) return <Alert tone="danger">{error}</Alert>;
  if (!detail) return <Loading />;

  const { order, events, messages } = detail;
  const party = (userId: string) => (userId === order.buyer_id ? "buyer" : "seller");

  return (
    <>
      <PageHeader
        back={{ href: "/admin", label: "Admin" }}
        eyebrow={<StatusBadge status={order.status} />}
        title={order.title}
        description={
          <>
            {formatRupiah(order.amount)} · fee {formatRupiah(order.platform_fee)} · ordered{" "}
            {formatDateTime(order.created_at)}
            <span className="mt-1 block font-mono text-xs text-faint">{order.id}</span>
          </>
        }
      />

      <div className="space-y-6">
        {order.requirements && (
          <Card as="section" className="p-5">
            <p className="mb-1.5 text-xs font-semibold tracking-wide text-muted uppercase">Buyer requirements</p>
            <p className="text-sm leading-relaxed whitespace-pre-line">{order.requirements}</p>
          </Card>
        )}

        <Card as="section" className="p-5 sm:p-6">
          <h2 className="mb-4 font-semibold">History</h2>
          <ol className="space-y-4 border-l border-line pl-5 text-sm">
            {events.map((e, i) => (
              <li key={i}>
                <span className="font-semibold">{e.actor_name ?? "System"}</span> {EVENT_LABEL[e.action] ?? e.action}
                <span className="text-muted"> · {formatDateTime(e.created_at)}</span>
                {e.note && <p className="mt-2 rounded-xl bg-subtle px-3 py-2 whitespace-pre-line">{e.note}</p>}
              </li>
            ))}
          </ol>
        </Card>

        <Card as="section" className="p-5 sm:p-6">
          <h2 className="mb-4 font-semibold">Messages</h2>
          {messages.length === 0 ? (
            <p className="text-sm text-muted">No messages.</p>
          ) : (
            <ul className="space-y-3 text-sm">
              {messages.map((m) => (
                <li key={m.id} className="rounded-xl border border-line p-3">
                  <p className="mb-1 flex flex-wrap items-center gap-2 text-xs text-muted">
                    <span className="font-semibold text-fg">{m.sender_name}</span>
                    <Badge tone={party(m.sender_id) === "buyer" ? "info" : "accent"}>{party(m.sender_id)}</Badge>
                    {formatDateTime(m.created_at)}
                  </p>
                  <p className="leading-relaxed whitespace-pre-line">{m.body}</p>
                </li>
              ))}
            </ul>
          )}
        </Card>
      </div>
    </>
  );
}
