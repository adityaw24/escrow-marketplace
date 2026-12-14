"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";

import { StatusBadge } from "@/components/status-badge";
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
        else setError("Could not load your orders. Is the API running?");
      });
  }, [router]);

  if (error) return <main className="p-8 text-red-600">{error}</main>;
  if (!orders) return <main className="p-8 text-sm opacity-60">Loading…</main>;

  return (
    <main className="mx-auto w-full max-w-4xl px-4 py-10">
      <h1 className="mb-6 text-2xl font-semibold">Orders</h1>
      {orders.length === 0 ? (
        <p className="opacity-70">
          No orders yet.{" "}
          <Link href="/listings" className="text-emerald-700 underline dark:text-emerald-400">
            Browse services
          </Link>
        </p>
      ) : (
        <ul className="divide-y divide-black/10 rounded-xl border border-black/10 dark:divide-white/15 dark:border-white/15">
          {orders.map((o) => (
            <li key={o.id}>
              <Link href={`/orders/${o.id}`} className="flex flex-wrap items-center gap-4 p-4 hover:bg-black/[0.03] dark:hover:bg-white/[0.04]">
                <div className="min-w-0 flex-1">
                  <p className="truncate font-medium">{o.title}</p>
                  <p className="text-xs opacity-60">
                    {o.my_role === "buyer" ? "You are buying" : "You are selling"} · {formatDateTime(o.created_at)}
                  </p>
                </div>
                <StatusBadge status={o.status} />
                <span className="w-32 text-right font-medium">{formatRupiah(o.amount)}</span>
              </Link>
            </li>
          ))}
        </ul>
      )}
    </main>
  );
}
