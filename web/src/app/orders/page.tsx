"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";

import { InboxIcon } from "@/components/icons";
import { StatusBadge } from "@/components/status-badge";
import { ButtonLink, Card, EmptyState, Loading, Page, PageHeader, PageMessage } from "@/components/ui";
import { ApiError, ordersApi, type Order } from "@/lib/api";
import { formatDateTime, formatRupiah } from "@/lib/format";

export default function OrdersPage() {
  const router = useRouter();
  const [orders, setOrders] = useState<Order[] | null>(null);
  const [error, setError] = useState<string | null>(null);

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

  return (
    <Page width="lg">
      <PageHeader title="Orders" description="Everything you are buying or selling, newest first." />
      {!orders ? (
        <Loading />
      ) : orders.length === 0 ? (
        <EmptyState
          icon={<InboxIcon size={20} />}
          title="No orders yet"
          description="When you order a service, or someone orders yours, it shows up here."
          action={<ButtonLink href="/listings">Browse services</ButtonLink>}
        />
      ) : (
        <Card as="section" className="overflow-hidden">
          <ul className="divide-y divide-line">
            {orders.map((o) => (
              <li key={o.id}>
                <Link
                  href={`/orders/${o.id}`}
                  className="flex flex-wrap items-center gap-x-4 gap-y-2 px-5 py-4 transition-colors hover:bg-subtle"
                >
                  <div className="min-w-0 flex-1 basis-56">
                    <p className="truncate font-semibold">{o.title}</p>
                    <p className="mt-0.5 text-xs text-muted">
                      {o.my_role === "buyer" ? "Buying" : "Selling"} · {formatDateTime(o.created_at)}
                    </p>
                  </div>
                  <StatusBadge status={o.status} />
                  <span className="w-32 text-right font-bold tabular-nums">{formatRupiah(o.amount)}</span>
                </Link>
              </li>
            ))}
          </ul>
        </Card>
      )}
    </Page>
  );
}
