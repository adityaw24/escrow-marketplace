import { Suspense } from "react";

import { Loading, Page } from "@/components/ui";

import { ReturnView } from "./return-view";

/** Xendit sends the buyer here after the payment page (success or failure redirect). */
export default function PaymentReturnPage({ params, searchParams }: PageProps<"/orders/[id]/payment/return">) {
  return (
    <Page width="sm" className="sm:py-20">
      <Suspense fallback={<Loading />}>
        {Promise.all([params, searchParams]).then(([{ id }, sp]) => (
          <ReturnView id={id} failed={sp.result === "failed"} />
        ))}
      </Suspense>
    </Page>
  );
}
