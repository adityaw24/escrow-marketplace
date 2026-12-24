import Link from "next/link";

import type { Listing } from "@/lib/api";
import { categoryStyle } from "@/lib/category-style";
import { categoryLabel, formatRupiah } from "@/lib/format";

import { ArrowRightIcon, ClockIcon, ShieldIcon } from "./icons";

export function ListingCard({ listing }: { listing: Listing }) {
  const style = categoryStyle(listing.category);
  return (
    <Link
      href={`/listings/${listing.id}`}
      className="group flex flex-col overflow-hidden rounded-2xl border border-line bg-surface shadow-sm transition duration-200 hover:-translate-y-1 hover:border-brand/40 hover:shadow-xl hover:shadow-indigo-500/15"
    >
      <div className={`relative h-32 bg-gradient-to-br ${style.gradient}`}>
        <div className="bg-stripes absolute inset-0" />
        <span className="absolute top-3 left-3 rounded-full bg-black/25 px-2.5 py-1 text-xs font-semibold text-white backdrop-blur">
          {categoryLabel(listing.category)}
        </span>
        <span className="absolute right-4 bottom-4 grid size-12 place-items-center rounded-2xl bg-white/20 text-white ring-1 ring-white/30 backdrop-blur transition-transform duration-300 group-hover:scale-110 group-hover:rotate-6">
          {style.icon(22)}
        </span>
      </div>
      <div className="flex flex-1 flex-col p-5">
        <h2 className="leading-snug font-bold text-balance transition-colors group-hover:text-brand-text">
          {listing.title}
        </h2>
        <p className="mt-2 mb-5 line-clamp-2 text-sm leading-relaxed text-muted">{listing.description}</p>
        <div className="mt-auto flex items-center gap-2 text-sm">
          <span className="grid size-7 shrink-0 place-items-center rounded-full bg-gradient-to-br from-indigo-400 to-fuchsia-500 text-xs font-bold text-white">
            {(listing.seller_name ?? "?").slice(0, 1).toUpperCase()}
          </span>
          <span className="truncate text-muted">{listing.seller_name}</span>
          <span className="ml-auto flex shrink-0 items-center gap-1 text-xs text-muted">
            <ClockIcon size={12} />
            {listing.delivery_days} days
          </span>
        </div>
        <div className="mt-4 flex items-center justify-between gap-3 border-t border-line pt-4">
          <div>
            <p className="text-[11px] font-medium text-faint uppercase">Starting at</p>
            <p className="text-lg font-extrabold tracking-tight tabular-nums">{formatRupiah(listing.price)}</p>
          </div>
          <span className="inline-flex items-center gap-1 rounded-full bg-brand-soft px-2.5 py-1 text-xs font-semibold text-brand-text">
            <ShieldIcon size={12} />
            Escrow
            <ArrowRightIcon size={12} className="transition-transform group-hover:translate-x-0.5" />
          </span>
        </div>
      </div>
    </Link>
  );
}
