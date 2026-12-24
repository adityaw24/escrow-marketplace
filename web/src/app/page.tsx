import { Suspense } from "react";

import {
  ArrowRightIcon,
  ChatIcon,
  CheckIcon,
  ClockIcon,
  LockIcon,
  ShieldIcon,
  SparkIcon,
  WalletIcon,
} from "@/components/icons";
import { ListingCard } from "@/components/listing-card";
import { ButtonLink } from "@/components/ui";
import { categoryStyle } from "@/lib/category-style";
import { CATEGORIES } from "@/lib/format";
import { searchListings } from "@/lib/server-api";

const STEPS = [
  {
    icon: <LockIcon size={20} />,
    title: "Pay into escrow",
    text: "Order a service and pay with QRIS, virtual account, e-wallet or card. The money is held, not sent to the seller.",
  },
  {
    icon: <ChatIcon size={20} />,
    title: "Work together",
    text: "Chat with the seller in real time, share requirements and ask for revisions until the work is right.",
  },
  {
    icon: <WalletIcon size={20} />,
    title: "Release on approval",
    text: "Accept the delivery and the seller is paid. If you never respond, it completes automatically after 3 days.",
  },
];

const POINTS = [
  "Every rupiah tracked in a double-entry ledger",
  "Unpaid orders cancel themselves after 25 hours",
  "Sellers withdraw to any Indonesian bank or e-wallet",
];

const PAYMENT_METHODS = ["QRIS", "Virtual account", "E-wallet", "Credit & debit card"];

const FEATURES = [
  {
    icon: <ShieldIcon size={20} />,
    title: "Held until you approve",
    text: "Funds sit in escrow, never with the seller, until you accept the delivery.",
  },
  {
    icon: <ClockIcon size={20} />,
    title: "Deadlines that enforce themselves",
    text: "Unpaid orders expire and silent buyers auto-complete, so nobody waits forever.",
  },
  {
    icon: <WalletIcon size={20} />,
    title: "A ledger for every rupiah",
    text: "Double-entry accounting keeps buyer, seller and platform balances in sync.",
  },
  {
    icon: <ChatIcon size={20} />,
    title: "Real-time order chat",
    text: "Talk to the seller inside the order, with the whole history kept in one place.",
  },
];

export default function Home() {
  return (
    <main className="flex-1">
      {/* Hero */}
      <section className="relative overflow-hidden">
        <div aria-hidden className="bg-glow absolute inset-0 -z-10" />
        <div aria-hidden className="bg-grid absolute inset-0 -z-10" />
        <div className="mx-auto grid w-full max-w-7xl items-center gap-14 px-4 pt-14 pb-16 sm:px-6 sm:pt-20 lg:grid-cols-[1.1fr_1fr] lg:px-8 lg:pt-24 lg:pb-24">
          <div>
            <span className="mb-6 inline-flex items-center gap-2 rounded-full border border-indigo-500/30 bg-brand-soft px-3 py-1 text-xs font-semibold text-brand-text">
              <span className="relative flex size-2">
                <span className="absolute inline-flex size-full animate-ping rounded-full bg-emerald-400 opacity-60" />
                <span className="relative inline-flex size-2 rounded-full bg-emerald-500" />
              </span>
              Escrow-protected payments
            </span>
            <h1 className="text-4xl leading-[1.05] font-extrabold tracking-tight text-balance sm:text-6xl lg:text-7xl">
              Hire freelancers{" "}
              <span className="bg-gradient-to-r from-indigo-500 via-violet-500 to-fuchsia-500 bg-clip-text text-transparent">
                without the risk.
              </span>
            </h1>
            <p className="mt-6 max-w-xl text-lg leading-relaxed text-muted text-pretty">
              Your payment is held safely in escrow and released to the seller only when you accept the work. No
              delivery, no payout.
            </p>
            <div className="mt-8 flex flex-wrap gap-3">
              <ButtonLink href="/listings" size="lg" className="shadow-lg shadow-indigo-500/30">
                Browse services
                <ArrowRightIcon />
              </ButtonLink>
              <ButtonLink href="/register" size="lg" variant="secondary">
                Create an account
              </ButtonLink>
            </div>
            <ul className="mt-9 grid gap-2.5 text-sm text-muted sm:grid-cols-1">
              {POINTS.map((p) => (
                <li key={p} className="flex items-center gap-2.5">
                  <span className="grid size-5 place-items-center rounded-full bg-brand-soft text-brand-text">
                    <CheckIcon size={12} />
                  </span>
                  {p}
                </li>
              ))}
            </ul>
          </div>
          <EscrowMockup />
        </div>
      </section>

      {/* Payment methods */}
      <section className="border-y border-line bg-surface/60">
        <div className="mx-auto flex w-full max-w-7xl flex-wrap items-center justify-center gap-x-8 gap-y-3 px-4 py-6 sm:px-6 lg:justify-between lg:px-8">
          <p className="text-xs font-semibold tracking-wider text-faint uppercase">Pay your way through Xendit</p>
          <ul className="flex flex-wrap items-center justify-center gap-2">
            {PAYMENT_METHODS.map((m) => (
              <li
                key={m}
                className="rounded-lg border border-line bg-page px-3 py-1.5 text-sm font-semibold text-muted"
              >
                {m}
              </li>
            ))}
          </ul>
        </div>
      </section>

      {/* How it works */}
      <section className="mx-auto w-full max-w-7xl px-4 py-20 sm:px-6 lg:px-8">
        <SectionHeading
          eyebrow="How it works"
          title="Three steps, zero guesswork"
          text="The money moves only when the work is done, so both sides can focus on the job."
        />
        <ol className="relative mt-12 grid gap-5 md:grid-cols-3">
          <div
            aria-hidden
            className="absolute top-11 right-[16%] left-[16%] hidden h-px bg-gradient-to-r from-indigo-500/0 via-indigo-500/50 to-indigo-500/0 md:block"
          />
          {STEPS.map((s, i) => (
            <li
              key={s.title}
              className="relative rounded-2xl border border-line bg-surface p-6 shadow-sm transition hover:-translate-y-1 hover:shadow-lg"
            >
              <div className="mb-5 flex items-center justify-between">
                <span className="grid size-12 place-items-center rounded-2xl bg-gradient-to-br from-indigo-500 to-violet-600 text-white shadow-md shadow-indigo-500/30">
                  {s.icon}
                </span>
                <span className="font-mono text-3xl font-bold text-line-strong">0{i + 1}</span>
              </div>
              <h3 className="text-lg font-bold">{s.title}</h3>
              <p className="mt-2 text-sm leading-relaxed text-muted">{s.text}</p>
            </li>
          ))}
        </ol>
      </section>

      {/* Featured services */}
      <section className="border-t border-line bg-surface/40">
        <div className="mx-auto w-full max-w-7xl px-4 py-20 sm:px-6 lg:px-8">
          <div className="flex flex-wrap items-end justify-between gap-4">
            <SectionHeading
              eyebrow="Marketplace"
              title="Services ready to order"
              text="Every one of them is paid into escrow."
            />
            <ButtonLink href="/listings" variant="secondary">
              Browse all
              <ArrowRightIcon />
            </ButtonLink>
          </div>
          <ul className="mt-8 flex flex-wrap gap-2">
            {CATEGORIES.map((c) => {
              const style = categoryStyle(c.value);
              return (
                <li key={c.value}>
                  <a
                    href={`/listings?category=${c.value}`}
                    className="inline-flex items-center gap-2 rounded-full border border-line bg-surface px-3.5 py-2 text-sm font-medium transition hover:-translate-y-0.5 hover:border-brand/40 hover:shadow-md"
                  >
                    <span
                      className={`grid size-6 place-items-center rounded-full bg-gradient-to-br text-white ${style.gradient}`}
                    >
                      {style.icon(12)}
                    </span>
                    {c.label}
                  </a>
                </li>
              );
            })}
          </ul>
          <Suspense fallback={<FeaturedSkeleton />}>
            <Featured />
          </Suspense>
        </div>
      </section>

      {/* Features */}
      <section className="mx-auto w-full max-w-7xl px-4 py-20 sm:px-6 lg:px-8">
        <SectionHeading
          eyebrow="Built for trust"
          title="Safer for buyers, fair for sellers"
          text="The rules live in the system, not in a promise."
        />
        <div className="mt-12 grid gap-5 sm:grid-cols-2 lg:grid-cols-4">
          {FEATURES.map((f) => (
            <div key={f.title} className="rounded-2xl border border-line bg-surface p-6 shadow-sm">
              <span className="grid size-11 place-items-center rounded-xl bg-brand-soft text-brand-text">{f.icon}</span>
              <h3 className="mt-4 font-bold">{f.title}</h3>
              <p className="mt-2 text-sm leading-relaxed text-muted">{f.text}</p>
            </div>
          ))}
        </div>
      </section>

      {/* Call to action */}
      <section className="mx-auto w-full max-w-7xl px-4 pb-20 sm:px-6 lg:px-8">
        <div className="relative overflow-hidden rounded-3xl bg-gradient-to-br from-indigo-600 via-violet-600 to-fuchsia-600 px-6 py-12 text-white shadow-xl shadow-indigo-500/25 sm:px-12 sm:py-16">
          <div aria-hidden className="bg-stripes absolute inset-0 opacity-60" />
          <div aria-hidden className="absolute -top-24 -right-24 size-72 rounded-full bg-white/15 blur-3xl" />
          <div className="relative flex flex-col items-start justify-between gap-8 lg:flex-row lg:items-center">
            <div className="max-w-2xl">
              <h2 className="text-3xl font-extrabold tracking-tight text-balance sm:text-4xl">
                Ready to hire, or to get paid for your skills?
              </h2>
              <p className="mt-3 text-white/85">
                Create a free account as a buyer or a seller. Escrow protects both sides from the first order.
              </p>
            </div>
            <div className="flex flex-wrap gap-3">
              <ButtonLink href="/register" size="lg" className="bg-white text-indigo-700 hover:bg-indigo-50">
                Get started free
                <ArrowRightIcon />
              </ButtonLink>
              <ButtonLink
                href="/listings"
                size="lg"
                variant="ghost"
                className="border border-white/40 text-white hover:bg-white/10 hover:text-white"
              >
                Browse services
              </ButtonLink>
            </div>
          </div>
        </div>
      </section>
    </main>
  );
}

function SectionHeading({ eyebrow, title, text }: { eyebrow: string; title: string; text?: string }) {
  return (
    <div className="max-w-2xl">
      <p className="flex items-center gap-2 text-xs font-bold tracking-widest text-brand-text uppercase">
        <SparkIcon size={13} />
        {eyebrow}
      </p>
      <h2 className="mt-3 text-3xl font-extrabold tracking-tight text-balance sm:text-4xl">{title}</h2>
      {text && <p className="mt-3 text-muted">{text}</p>}
    </div>
  );
}

async function Featured() {
  let items;
  try {
    items = (await searchListings(new URLSearchParams({ page: "1", page_size: "3" }))).items;
  } catch {
    return null;
  }
  if (items.length === 0) return null;
  return (
    <div className="mt-8 grid gap-5 sm:grid-cols-2 lg:grid-cols-3">
      {items.map((l) => (
        <ListingCard key={l.id} listing={l} />
      ))}
    </div>
  );
}

function FeaturedSkeleton() {
  return (
    <div className="mt-8 grid gap-5 sm:grid-cols-2 lg:grid-cols-3" aria-hidden>
      {[0, 1, 2].map((i) => (
        <div key={i} className="h-80 animate-pulse rounded-2xl border border-line bg-surface" />
      ))}
    </div>
  );
}

/** Decorative example of an order in escrow: shows the product idea at a glance. */
function EscrowMockup() {
  const timeline = [
    { label: "Paid into escrow", time: "Mon 09:12", done: true },
    { label: "Seller started work", time: "Mon 10:40", done: true },
    { label: "Delivered for review", time: "Wed 16:05", current: true },
    { label: "Released to seller", time: "After you accept" },
  ];
  return (
    <div aria-hidden className="relative mx-auto w-full max-w-md lg:max-w-none">
      <div className="absolute -inset-6 -z-10 rounded-[2.5rem] bg-gradient-to-br from-indigo-500/25 via-violet-500/10 to-fuchsia-500/20 blur-2xl" />
      <div className="float-y rounded-3xl border border-line bg-surface p-5 shadow-2xl shadow-indigo-950/15 sm:p-6">
        <div className="flex items-center gap-3">
          <span className="grid size-11 place-items-center rounded-xl bg-gradient-to-br from-sky-500 to-indigo-500 text-white">
            <SparkIcon size={20} />
          </span>
          <div className="min-w-0 flex-1">
            <p className="truncate font-bold">Company profile website</p>
            <p className="text-xs text-muted">Order #ESC-2041 · Studio Rangkai</p>
          </div>
          <span className="rounded-full bg-amber-50 px-2.5 py-1 text-xs font-semibold text-amber-800 ring-1 ring-amber-200 ring-inset dark:bg-amber-950/60 dark:text-amber-300 dark:ring-amber-900">
            In review
          </span>
        </div>

        <div className="mt-5 rounded-2xl bg-gradient-to-br from-indigo-500 via-violet-500 to-fuchsia-500 p-5 text-white">
          <p className="flex items-center gap-1.5 text-xs font-semibold text-white/80">
            <LockIcon size={13} />
            Held in escrow
          </p>
          <p className="mt-1 text-3xl font-extrabold tracking-tight tabular-nums">Rp 2.500.000</p>
          <div className="mt-4 h-1.5 overflow-hidden rounded-full bg-white/25">
            <div className="h-full w-3/4 rounded-full bg-white" />
          </div>
          <p className="mt-2 text-xs text-white/80">Step 3 of 4 · released when you accept</p>
        </div>

        <ol className="mt-5 space-y-3">
          {timeline.map((t) => (
            <li key={t.label} className="flex items-center gap-3 text-sm">
              <span
                className={
                  t.done
                    ? "grid size-6 place-items-center rounded-full bg-indigo-500 text-white"
                    : t.current
                      ? "grid size-6 place-items-center rounded-full border-2 border-amber-500 bg-amber-500/10"
                      : "grid size-6 place-items-center rounded-full border-2 border-line-strong"
                }
              >
                {t.done && <CheckIcon size={13} />}
                {t.current && <span className="size-2 rounded-full bg-amber-500" />}
              </span>
              <span className={t.done || t.current ? "font-medium" : "text-muted"}>{t.label}</span>
              <span className="ml-auto text-xs text-faint">{t.time}</span>
            </li>
          ))}
        </ol>

        <div className="mt-5 flex gap-2">
          <span className="flex-1 rounded-xl bg-brand py-2.5 text-center text-sm font-semibold text-brand-fg">
            Accept &amp; release
          </span>
          <span className="rounded-xl border border-line-strong px-4 py-2.5 text-sm font-semibold">Ask revision</span>
        </div>
      </div>

      <div className="absolute -bottom-5 -left-3 hidden rounded-2xl border border-line bg-surface px-4 py-3 shadow-xl sm:block">
        <p className="flex items-center gap-2 text-sm font-semibold">
          <span className="grid size-7 place-items-center rounded-full bg-brand-soft text-brand-text">
            <ShieldIcon size={14} />
          </span>
          Buyer protected
        </p>
      </div>
    </div>
  );
}
