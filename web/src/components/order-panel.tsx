"use client";

import { useRouter } from "next/navigation";
import { useState } from "react";

import { FormError, FormField, textareaClass } from "@/components/form";
import { Alert, Button, ButtonLink } from "@/components/ui";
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
      <Alert tone="info" title="Log in to order">
        <p>You need a buyer account to order this service.</p>
        <div className="flex gap-2 pt-2">
          <ButtonLink href="/login" size="sm">
            Log in
          </ButtonLink>
          <ButtonLink href="/register" size="sm" variant="secondary">
            Register
          </ButtonLink>
        </div>
      </Alert>
    );

  return (
    <div>
      <FormError message={error} />
      <FormField label="What do you need?" hint="Optional. You can also explain it in the chat later.">
        <textarea
          value={requirements}
          onChange={(e) => setRequirements(e.target.value)}
          maxLength={2000}
          rows={3}
          placeholder="Brand name, colours, references…"
          className={textareaClass}
        />
      </FormField>
      <Button onClick={order} loading={pending} block size="lg">
        {pending ? "Placing order…" : "Order now"}
      </Button>
    </div>
  );
}
