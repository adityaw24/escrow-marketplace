import { ArrowRightIcon, ChatIcon, CheckIcon, ClockIcon, LockIcon, ShieldIcon, WalletIcon } from "@/components/icons";
import { ButtonLink, Card } from "@/components/ui";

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

export default function Home() {
  return (
    <main className="flex-1">
      <section className="mx-auto w-full max-w-6xl px-4 pt-16 pb-12 sm:px-6 sm:pt-24 sm:pb-16">
        <div className="max-w-3xl">
          <span className="mb-5 inline-flex items-center gap-2 rounded-full border border-line bg-surface px-3 py-1 text-xs font-semibold text-muted shadow-xs">
            <ShieldIcon size={14} className="text-brand-text" />
            Escrow-protected payments
          </span>
          <h1 className="text-4xl font-extrabold tracking-tight text-balance sm:text-6xl">
            Hire freelancers <span className="text-brand-text">without the risk.</span>
          </h1>
          <p className="mt-5 max-w-2xl text-lg leading-relaxed text-muted text-pretty">
            Your payment is held safely in escrow and released to the seller only when you accept the work. No delivery,
            no payout.
          </p>
          <div className="mt-8 flex flex-wrap gap-3">
            <ButtonLink href="/listings" size="lg">
              Browse services
              <ArrowRightIcon />
            </ButtonLink>
            <ButtonLink href="/register" size="lg" variant="secondary">
              Create an account
            </ButtonLink>
          </div>
          <ul className="mt-8 flex flex-wrap gap-x-6 gap-y-2 text-sm text-muted">
            {POINTS.map((p) => (
              <li key={p} className="flex items-center gap-2">
                <CheckIcon size={15} className="text-brand-text" />
                {p}
              </li>
            ))}
          </ul>
        </div>
      </section>

      <section className="mx-auto w-full max-w-6xl px-4 pb-20 sm:px-6">
        <h2 className="mb-6 flex items-center gap-2 text-sm font-semibold tracking-wide text-muted uppercase">
          <ClockIcon size={15} />
          How it works
        </h2>
        <ol className="grid gap-4 md:grid-cols-3">
          {STEPS.map((s, i) => (
            <Card key={s.title} as="li" className="p-6">
              <div className="mb-4 flex items-center justify-between">
                <span className="grid size-11 place-items-center rounded-xl bg-brand-soft text-brand-text">
                  {s.icon}
                </span>
                <span className="text-sm font-bold text-faint">0{i + 1}</span>
              </div>
              <h3 className="font-bold">{s.title}</h3>
              <p className="mt-2 text-sm leading-relaxed text-muted">{s.text}</p>
            </Card>
          ))}
        </ol>
      </section>
    </main>
  );
}
