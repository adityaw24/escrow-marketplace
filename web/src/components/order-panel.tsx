"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";

import { FormError, inputClass } from "@/components/form";
import { ApiError, ordersApi } from "@/lib/api";

export function OrderPanel({ listingId }: { listingId: string }) {
  const router = useRouter();
  const [requirements, setRequirements] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [needsLogin, setNeedsLogin] = useState(false);
  const [pending, setPending] = useState(false);

  async function order() {
    setPending(true);
    setError(null);
    try {
      const { order } = await ordersApi.create(listingId, requirements);
      router.push(`/orders/${order.id}`);
    } catch (err) {
      setPending(false);
      if (err instanceof ApiError && err.status === 401) setNeedsLogin(true);
      else if (err instanceof ApiError && err.status === 403) setError("Only buyer accounts can place orders.");
      else setError(err instanceof ApiError ? err.message : "Could not reach the server");
    }
  }

  if (needsLogin)
    return (
      <p className="text-sm">
        <Link href="/login" className="font-medium text-emerald-700 underline dark:text-emerald-400">
          Log in
        </Link>{" "}
        as a buyer to order this service.
      </p>
    );

  return (
    <div>
      <FormError message={error} />
      <label className="mb-3 block text-sm">
        <span className="mb-1 block font-medium">What do you need? (optional)</span>
        <textarea
          value={requirements}
          onChange={(e) => setRequirements(e.target.value)}
          maxLength={2000}
          rows={3}
          className={inputClass}
        />
      </label>
      <button
        onClick={order}
        disabled={pending}
        className="w-full rounded-md bg-emerald-600 px-4 py-2 font-medium text-white hover:bg-emerald-700 disabled:opacity-60"
      >
        {pending ? "Placing order…" : "Order now"}
      </button>
    </div>
  );
}
