import { notFound } from "next/navigation";
import { Suspense } from "react";

import { CheckIcon, ClockIcon, ShieldIcon } from "@/components/icons";
import { OrderPanel } from "@/components/order-panel";
import { Badge, Card, Loading, Page, PageHeader } from "@/components/ui";
import { categoryLabel, formatRupiah } from "@/lib/format";
import { getListing } from "@/lib/server-api";

export default function ListingPage({ params }: PageProps<"/listings/[id]">) {
  return (
    <Page width="lg">
      <Suspense fallback={<Loading />}>
        {params.then(({ id }) => (
          <ListingDetail id={id} />
        ))}
      </Suspense>
    </Page>
  );
}

async function ListingDetail({ id }: { id: string }) {
  const listing = await getListing(id);
  if (!listing) notFound();

  return (
    <>
      <PageHeader
        back={{ href: "/listings", label: "All services" }}
        eyebrow={<Badge tone="brand">{categoryLabel(listing.category)}</Badge>}
        title={listing.title}
        description={
          <span className="flex items-center gap-2">
            <span className="grid size-6 place-items-center rounded-full bg-subtle text-xs font-bold">
              {(listing.seller_name ?? "?").slice(0, 1).toUpperCase()}
            </span>
            Offered by <span className="font-semibold text-fg">{listing.seller_name}</span>
          </span>
        }
      />
      <div className="grid items-start gap-6 lg:grid-cols-[1fr_22rem]">
        <Card as="article" className="p-6 sm:p-8">
          <h2 className="mb-3 text-sm font-semibold tracking-wide text-muted uppercase">About this service</h2>
          <p className="leading-relaxed whitespace-pre-line">{listing.description}</p>
        </Card>
        <Card as="aside" className="p-6 lg:sticky lg:top-24">
          <p className="text-sm text-muted">Price</p>
          <p className="text-3xl font-extrabold tracking-tight tabular-nums">{formatRupiah(listing.price)}</p>
          <p className="mt-2 mb-6 flex items-center gap-1.5 text-sm text-muted">
            <ClockIcon size={15} />
            Delivered in {listing.delivery_days} days
          </p>
          <OrderPanel listingId={listing.id} />
          <ul className="mt-6 space-y-2 border-t border-line pt-5 text-xs text-muted">
            <li className="flex gap-2">
              <ShieldIcon size={14} className="mt-px shrink-0 text-brand-text" />
              Your payment is held in escrow until you accept the work.
            </li>
            <li className="flex gap-2">
              <CheckIcon size={14} className="mt-px shrink-0 text-brand-text" />
              Ask for revisions before you accept.
            </li>
          </ul>
        </Card>
      </div>
    </>
  );
}
