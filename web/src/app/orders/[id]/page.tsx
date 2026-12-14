import { Suspense } from "react";

import { Loading, Page } from "@/components/ui";

import { OrderView } from "./order-view";

export default function OrderPage({ params }: PageProps<"/orders/[id]">) {
  return (
    <Page width="xl">
      <Suspense fallback={<Loading />}>
        {params.then(({ id }) => (
          <OrderView id={id} />
        ))}
      </Suspense>
    </Page>
  );
}
