import Link from "next/link";
import { notFound } from "next/navigation";
import { Suspense } from "react";

import { categoryLabel, formatRupiah } from "@/lib/format";
import { getListing } from "@/lib/server-api";

export default function ListingPage({ params }: PageProps<"/listings/[id]">) {
  return (
    <main className="mx-auto w-full max-w-3xl px-4 py-10">
      <Link href="/listings" className="mb-6 inline-block text-sm opacity-70 hover:opacity-100">
        ← All services
      </Link>
      <Suspense fallback={<p className="text-sm opacity-60">Loading…</p>}>
        {params.then(({ id }) => (
          <ListingDetail id={id} />
        ))}
      </Suspense>
    </main>
  );
}

async function ListingDetail({ id }: { id: string }) {
  const listing = await getListing(id);
  if (!listing) notFound();

  return (
    <article className="grid gap-8 md:grid-cols-[1fr_16rem]">
      <div>
        <span className="text-xs font-medium uppercase tracking-wide text-emerald-700 dark:text-emerald-400">
          {categoryLabel(listing.category)}
        </span>
        <h1 className="mb-2 mt-1 text-3xl font-semibold">{listing.title}</h1>
        <p className="mb-6 text-sm opacity-70">by {listing.seller_name}</p>
        <p className="whitespace-pre-line leading-relaxed">{listing.description}</p>
      </div>
      <aside className="h-fit rounded-xl border border-black/10 p-5 dark:border-white/15">
        <p className="text-2xl font-semibold">{formatRupiah(listing.price)}</p>
        <p className="mb-5 text-sm opacity-70">Delivered in {listing.delivery_days} days</p>
        <button
          disabled
          title="Ordering arrives in the next phase"
          className="w-full rounded-md bg-emerald-600 px-4 py-2 font-medium text-white opacity-50"
        >
          Order (coming soon)
        </button>
        <p className="mt-3 text-xs opacity-60">Your payment is held in escrow until you accept the work.</p>
      </aside>
    </article>
  );
}
