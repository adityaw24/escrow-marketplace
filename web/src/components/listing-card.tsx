import Link from "next/link";

import type { Listing } from "@/lib/api";
import { categoryLabel, formatRupiah } from "@/lib/format";

export function ListingCard({ listing }: { listing: Listing }) {
  return (
    <Link
      href={`/listings/${listing.id}`}
      className="flex flex-col rounded-xl border border-black/10 p-5 transition hover:border-emerald-600 dark:border-white/15"
    >
      <span className="mb-2 text-xs font-medium uppercase tracking-wide text-emerald-700 dark:text-emerald-400">
        {categoryLabel(listing.category)}
      </span>
      <h2 className="mb-2 font-semibold leading-snug">{listing.title}</h2>
      <p className="mb-4 line-clamp-2 text-sm opacity-70">{listing.description}</p>
      <div className="mt-auto flex items-end justify-between text-sm">
        <span className="opacity-70">by {listing.seller_name}</span>
        <span className="text-right">
          <span className="block font-semibold">{formatRupiah(listing.price)}</span>
          <span className="text-xs opacity-60">{listing.delivery_days}-day delivery</span>
        </span>
      </div>
    </Link>
  );
}
