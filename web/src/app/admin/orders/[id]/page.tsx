import { Suspense } from "react";

import { AdminOrderView } from "./admin-order-view";

export default function AdminOrderPage({ params }: PageProps<"/admin/orders/[id]">) {
  return (
    <main className="mx-auto w-full max-w-4xl px-4 py-10">
      <Suspense fallback={<p className="text-sm opacity-60">Loading…</p>}>
        {params.then(({ id }) => (
          <AdminOrderView id={id} />
        ))}
      </Suspense>
    </main>
  );
}
