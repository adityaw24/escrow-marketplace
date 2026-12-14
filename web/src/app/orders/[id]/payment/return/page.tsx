import { Suspense } from "react";

import { ReturnView } from "./return-view";

/** Xendit sends the buyer here after the payment page (success or failure redirect). */
export default function PaymentReturnPage({
  params,
  searchParams,
}: PageProps<"/orders/[id]/payment/return">) {
  return (
    <main className="mx-auto w-full max-w-md px-4 py-16">
      <Suspense fallback={<p className="text-sm opacity-60">Loading…</p>}>
        {Promise.all([params, searchParams]).then(([{ id }, sp]) => (
          <ReturnView id={id} failed={sp.result === "failed"} />
        ))}
      </Suspense>
    </main>
  );
}
