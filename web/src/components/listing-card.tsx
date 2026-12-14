import Link from "next/link";

import type { Listing } from "@/lib/api";
import { categoryLabel, formatRupiah } from "@/lib/format";

import { ClockIcon } from "./icons";
import { Badge } from "./ui";

export function ListingCard({ listing }: { listing: Listing }) {
  return (
    <Link
      href={`/listings/${listing.id}`}
      className="group flex flex-col rounded-2xl border border-line bg-surface p-5 shadow-sm transition hover:-translate-y-0.5 hover:border-brand/40 hover:shadow-md"
    >
      <div className="mb-3">
        <Badge tone="brand">{categoryLabel(listing.category)}</Badge>
      </div>
      <h2 className="mb-2 leading-snug font-bold group-hover:text-brand-text">{listing.title}</h2>
      <p className="mb-5 line-clamp-2 text-sm leading-relaxed text-muted">{listing.description}</p>
      <div className="mt-auto flex items-end justify-between gap-3 border-t border-line pt-4 text-sm">
        <div className="flex min-w-0 items-center gap-2">
          <span className="grid size-7 shrink-0 place-items-center rounded-full bg-subtle text-xs font-bold text-muted">
            {(listing.seller_name ?? "?").slice(0, 1).toUpperCase()}
          </span>
          <span className="truncate text-muted">{listing.seller_name}</span>
        </div>
        <div className="text-right">
          <p className="font-bold tabular-nums">{formatRupiah(listing.price)}</p>
          <p className="flex items-center justify-end gap-1 text-xs text-muted">
            <ClockIcon size={12} />
            {listing.delivery_days} days
          </p>
        </div>
      </div>
    </Link>
  );
}
