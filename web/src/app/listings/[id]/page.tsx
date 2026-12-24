import {
  ArrowLeft,
  CircleCheck,
  Clock,
  CreditCard,
  FileText,
  Handshake,
  Lock,
  MessageSquare,
  RotateCcw,
  ShieldCheck,
  Wallet,
} from "lucide-react";
import Link from "next/link";
import { notFound } from "next/navigation";
import { Suspense } from "react";

import { OrderPanel } from "@/components/order-panel";
import { Loading, Page } from "@/components/ui";
import { categoryStyle } from "@/lib/category-style";
import { categoryLabel, formatRupiah } from "@/lib/format";
import { getListing } from "@/lib/server-api";

export default function ListingPage({ params }: PageProps<"/listings/[id]">) {
  return (
    <Page width="xl">
      <Suspense fallback={<Loading />}>
        {params.then(({ id }) => (
          <ListingDetail id={id} />
        ))}
      </Suspense>
    </Page>
  );
}

const FLOW = [
  { icon: FileText, title: "Order", text: "Tell the seller what you need." },
  { icon: Lock, title: "Pay into escrow", text: "Your money is held safely, not paid out." },
  { icon: MessageSquare, title: "Seller delivers", text: "Chat, review and ask for revisions." },
  { icon: Handshake, title: "You accept", text: "Only then is the seller paid." },
];

const PAY_METHODS = ["QRIS", "Virtual account", "E-wallet", "Card"];

async function ListingDetail({ id }: { id: string }) {
  const listing = await getListing(id);
  if (!listing) notFound();

  const style = categoryStyle(listing.category);
  const seller = listing.seller_name ?? "Seller";

  return (
    <>
      <Link
        href="/listings"
        className="mb-5 inline-flex items-center gap-1.5 text-sm font-medium text-muted transition-colors hover:text-fg"
      >
        <ArrowLeft size={15} />
        All services
      </Link>

      {/* Cover */}
      <header
        className={`relative mb-8 overflow-hidden rounded-3xl bg-gradient-to-br ${style.gradient} px-6 py-10 text-white shadow-xl sm:px-10 sm:py-14`}
      >
        <div aria-hidden className="bg-stripes absolute inset-0 opacity-25" />
        <div aria-hidden className="absolute -top-10 -right-6 opacity-15 sm:right-10">
          {style.icon(220)}
        </div>
        <div className="relative max-w-3xl">
          <span className="inline-flex items-center gap-1.5 rounded-full bg-white/20 px-3 py-1 text-xs font-semibold ring-1 ring-white/30 backdrop-blur">
            {style.icon(13)}
            {categoryLabel(listing.category)}
          </span>
          <h1 className="mt-4 text-3xl font-extrabold tracking-tight text-balance sm:text-5xl">{listing.title}</h1>
          <div className="mt-6 flex flex-wrap items-center gap-x-6 gap-y-3 text-sm">
            <span className="flex items-center gap-2.5">
              <span className="grid size-9 place-items-center rounded-full bg-white/25 font-bold ring-2 ring-white/40">
                {seller.slice(0, 1).toUpperCase()}
              </span>
              <span>
                <span className="block text-xs text-white/75">Offered by</span>
                <span className="font-semibold">{seller}</span>
              </span>
            </span>
            <span className="flex items-center gap-1.5 text-white/90">
              <Clock size={15} />
              Delivered in {listing.delivery_days} {listing.delivery_days === 1 ? "day" : "days"}
            </span>
            <span className="flex items-center gap-1.5 text-white/90">
              <ShieldCheck size={15} />
              Escrow protected
            </span>
          </div>
        </div>
      </header>

      <div className="grid items-start gap-6 lg:grid-cols-[minmax(0,1fr)_24rem]">
        <div className="min-w-0 space-y-6">
          <section className="rounded-3xl border border-line bg-surface p-6 shadow-sm sm:p-8">
            <h2 className="text-lg font-bold tracking-tight">About this service</h2>
            <p className="mt-3 leading-relaxed whitespace-pre-line text-muted">{listing.description}</p>

            <ul className="mt-6 grid gap-3 border-t border-line pt-6 sm:grid-cols-3">
              {[
                { icon: Clock, label: "Delivery", value: `${listing.delivery_days} ${listing.delivery_days === 1 ? "day" : "days"}` },
                { icon: RotateCcw, label: "Revisions", value: "Before you accept" },
                { icon: Wallet, label: "Payment", value: "Held in escrow" },
              ].map((f) => (
                <li key={f.label} className="flex items-center gap-3 rounded-2xl bg-subtle/70 p-3">
                  <span className="grid size-9 shrink-0 place-items-center rounded-xl bg-brand-soft text-brand-text">
                    <f.icon size={17} />
                  </span>
                  <span>
                    <span className="block text-xs text-muted">{f.label}</span>
                    <span className="block text-sm font-semibold">{f.value}</span>
                  </span>
                </li>
              ))}
            </ul>
          </section>

          <section className="rounded-3xl border border-line bg-surface p-6 shadow-sm sm:p-8">
            <h2 className="text-lg font-bold tracking-tight">How your payment is protected</h2>
            <ol className="relative mt-6 grid gap-6 sm:grid-cols-4 sm:gap-4">
              <span
                aria-hidden
                className="absolute top-5 right-[12.5%] left-[12.5%] hidden h-0.5 bg-gradient-to-r from-indigo-500 via-violet-500 to-fuchsia-500 opacity-40 sm:block"
              />
              {FLOW.map((s, i) => (
                <li key={s.title} className="relative flex gap-4 sm:flex-col sm:items-center sm:text-center">
                  <span className="relative grid size-10 shrink-0 place-items-center rounded-full bg-gradient-to-br from-indigo-500 to-violet-600 text-white shadow-md shadow-indigo-500/30">
                    <s.icon size={17} />
                    <span className="absolute -top-1 -right-1 grid size-5 place-items-center rounded-full bg-surface text-[10px] font-bold text-brand-text ring-1 ring-line">
                      {i + 1}
                    </span>
                  </span>
                  <span>
                    <span className="block text-sm font-semibold">{s.title}</span>
                    <span className="mt-0.5 block text-xs text-muted">{s.text}</span>
                  </span>
                </li>
              ))}
            </ol>
          </section>
        </div>

        <aside className="overflow-hidden rounded-3xl border border-line bg-surface shadow-lg shadow-indigo-500/5 lg:sticky lg:top-24">
          <div className="border-b border-line bg-gradient-to-br from-indigo-500/10 via-violet-500/5 to-transparent p-6">
            <p className="text-sm text-muted">Price</p>
            <p className="text-4xl font-extrabold tracking-tight tabular-nums">{formatRupiah(listing.price)}</p>
            <p className="mt-3 inline-flex items-center gap-1.5 rounded-full bg-surface px-3 py-1 text-xs font-medium text-muted ring-1 ring-line">
              <Clock size={13} />
              Delivered in {listing.delivery_days} {listing.delivery_days === 1 ? "day" : "days"}
            </p>
          </div>

          <div className="p-6">
            <OrderPanel listingId={listing.id} />

            <ul className="mt-6 space-y-2.5 text-sm">
              {[
                "Your payment is held in escrow until you accept the work.",
                "Ask for revisions before you accept.",
                "Cancel before paying at no cost.",
              ].map((t) => (
                <li key={t} className="flex gap-2.5 text-muted">
                  <CircleCheck size={16} className="mt-0.5 shrink-0 text-emerald-500" />
                  {t}
                </li>
              ))}
            </ul>

            <div className="mt-6 border-t border-line pt-5">
              <p className="flex items-center gap-1.5 text-xs font-semibold text-faint">
                <CreditCard size={13} />
                Pay with Xendit
              </p>
              <ul className="mt-2 flex flex-wrap gap-1.5">
                {PAY_METHODS.map((m) => (
                  <li key={m} className="rounded-lg bg-subtle px-2.5 py-1 text-xs font-medium text-muted">
                    {m}
                  </li>
                ))}
              </ul>
            </div>
          </div>
        </aside>
      </div>
    </>
  );
}
