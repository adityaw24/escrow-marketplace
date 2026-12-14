import { Suspense } from "react";

import { Loading, Page } from "@/components/ui";

import { AdminOrderView } from "./admin-order-view";

export default function AdminOrderPage({ params }: PageProps<"/admin/orders/[id]">) {
  return (
    <Page width="lg">
      <Suspense fallback={<Loading />}>
        {params.then(({ id }) => (
          <AdminOrderView id={id} />
        ))}
      </Suspense>
    </Page>
  );
}
