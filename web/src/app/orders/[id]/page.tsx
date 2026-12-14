import { Suspense } from "react";

import { OrderView } from "./order-view";

export default function OrderPage({ params }: PageProps<"/orders/[id]">) {
  return (
    <main className="mx-auto w-full max-w-4xl px-4 py-10">
      <Suspense fallback={<p className="text-sm opacity-60">Loading…</p>}>
        {params.then(({ id }) => (
          <OrderView id={id} />
        ))}
      </Suspense>
    </main>
  );
}
