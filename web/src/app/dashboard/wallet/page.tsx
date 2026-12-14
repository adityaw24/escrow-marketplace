"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState, type FormEvent } from "react";

import { Field, FormError, FormField, SubmitButton, inputClass, selectClass } from "@/components/form";
import { WalletIcon } from "@/components/icons";
import {
  Alert,
  Badge,
  ButtonLink,
  Card,
  EmptyState,
  Loading,
  Page,
  PageHeader,
  PageMessage,
  SectionTitle,
  Stat,
  type Tone,
} from "@/components/ui";
import { ApiError, authApi, walletApi, type LedgerEntry, type PayoutStatus, type WalletDetail } from "@/lib/api";
import { formatDateTime, formatRupiah } from "@/lib/format";

type State =
  | { kind: "loading" }
  | { kind: "not-seller" }
  | { kind: "error"; message: string }
  | { kind: "ready"; detail: WalletDetail; entries: LedgerEntry[] };

const PAYOUT_STATUS: Record<PayoutStatus, { label: string; tone: Tone }> = {
  pending: { label: "Sending", tone: "warning" },
  processing: { label: "On its way", tone: "info" },
  succeeded: { label: "Arrived", tone: "success" },
  failed: { label: "Failed, refunded", tone: "danger" },
  reversed: { label: "Returned by bank", tone: "danger" },
};

const ENTRY_LABEL: Record<LedgerEntry["kind"], string> = {
  escrow_released: "Order completed",
  payout_requested: "Withdrawal",
  payout_failed: "Withdrawal failed, refunded",
  payout_reversed: "Withdrawal returned by bank",
};

export default function WalletPage() {
  const router = useRouter();
  const [state, setState] = useState<State>({ kind: "loading" });

  const reload = useCallback(
    () =>
      Promise.all([walletApi.get(), walletApi.entries()]).then(([detail, { items }]) =>
        setState({ kind: "ready", detail, entries: items }),
      ),
    [],
  );

  useEffect(() => {
    authApi
      .me()
      .then(({ user }) => (user.role === "seller" ? reload() : setState({ kind: "not-seller" })))
      .catch((err) => {
        if (err instanceof ApiError && err.status === 401) router.replace("/login");
        else setState({ kind: "error", message: "Could not load your wallet. Please try again in a moment." });
      });
  }, [router, reload]);

  // While a payout is on its way, check for updates.
  const inFlight =
    state.kind === "ready" && state.detail.payouts.some((p) => p.status === "pending" || p.status === "processing");
  useEffect(() => {
    if (!inFlight) return;
    const id = setInterval(() => reload().catch(() => {}), 10_000);
    return () => clearInterval(id);
  }, [inFlight, reload]);

  if (state.kind === "loading")
    return (
      <Page width="xl">
        <Loading />
      </Page>
    );
  if (state.kind === "error") return <PageMessage title="Something went wrong">{state.message}</PageMessage>;
  if (state.kind === "not-seller")
    return (
      <Page width="md">
        <EmptyState
          icon={<WalletIcon size={20} />}
          title="Only seller accounts have a wallet"
          description="Sellers receive the money from completed orders here."
          action={<ButtonLink href="/dashboard">Back to dashboard</ButtonLink>}
        />
      </Page>
    );

  const { detail, entries } = state;
  const { wallet } = detail;

  return (
    <Page width="xl">
      <PageHeader
        back={{ href: "/dashboard", label: "Dashboard" }}
        title="Wallet"
        description="Money from completed orders, and withdrawals to your bank or e-wallet."
      />

      <dl className="mb-10 grid grid-cols-2 gap-3 lg:grid-cols-4">
        <Stat label="Available to withdraw" value={formatRupiah(wallet.available)} emphasis />
        <Stat label="In escrow" value={formatRupiah(wallet.in_escrow)} hint="Released when buyers accept your work" />
        <Stat label="On its way" value={formatRupiah(wallet.in_transit)} />
        <Stat label="Paid out" value={formatRupiah(wallet.paid_out)} />
      </dl>

      <div className="grid items-start gap-8 lg:grid-cols-[1fr_24rem]">
        <div className="space-y-10">
          <section>
            <SectionTitle>Withdrawals</SectionTitle>
            {detail.payouts.length === 0 ? (
              <EmptyState title="No withdrawals yet" description="Withdraw your available balance with the form." />
            ) : (
              <Card className="overflow-hidden">
                <ul className="divide-y divide-line">
                  {detail.payouts.map((p) => {
                    const channel = detail.channels.find((c) => c.code === p.channel_code);
                    const status = PAYOUT_STATUS[p.status];
                    return (
                      <li key={p.id} className="flex flex-wrap items-center justify-between gap-3 px-5 py-4 text-sm">
                        <div className="min-w-0">
                          <p className="font-bold tabular-nums">{formatRupiah(p.amount)}</p>
                          <p className="text-muted">
                            {channel?.name ?? p.channel_code} {p.account_number} · {p.account_holder_name}
                          </p>
                          <p className="text-xs text-faint">
                            {formatDateTime(p.created_at)}
                            {p.failure_code && ` · ${p.failure_code}`}
                          </p>
                        </div>
                        <Badge tone={status.tone} dot>
                          {status.label}
                        </Badge>
                      </li>
                    );
                  })}
                </ul>
              </Card>
            )}
          </section>

          <section>
            <SectionTitle>History</SectionTitle>
            {entries.length === 0 ? (
              <EmptyState title="Nothing here yet" description="Money from completed orders shows up here." />
            ) : (
              <Card className="overflow-hidden">
                <ul className="divide-y divide-line">
                  {entries.map((e) => (
                    <li key={e.id} className="flex items-center justify-between gap-4 px-5 py-4 text-sm">
                      <div className="min-w-0">
                        <p className="font-semibold">{ENTRY_LABEL[e.kind] ?? e.kind}</p>
                        <p className="truncate text-xs text-muted">
                          {e.order_id ? (
                            <Link href={`/orders/${e.order_id}`} className="hover:text-fg hover:underline">
                              {e.order_title}
                            </Link>
                          ) : null}
                          {e.order_id ? " · " : ""}
                          {formatDateTime(e.created_at)}
                        </p>
                      </div>
                      <span
                        className={`font-bold whitespace-nowrap tabular-nums ${e.amount > 0 ? "text-brand-text" : "text-muted"}`}
                      >
                        {e.amount > 0 ? "+" : "−"}
                        {formatRupiah(Math.abs(e.amount))}
                      </span>
                    </li>
                  ))}
                </ul>
              </Card>
            )}
          </section>
        </div>

        <WithdrawForm detail={detail} onDone={reload} />
      </div>
    </Page>
  );
}

function WithdrawForm({ detail, onDone }: { detail: WalletDetail; onDone: () => Promise<void> }) {
  const [channelCode, setChannelCode] = useState(detail.channels[0]?.code ?? "");
  const [amount, setAmount] = useState("");
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [fields, setFields] = useState<Record<string, string>>({});
  const [notice, setNotice] = useState<string | null>(null);

  const channel = detail.channels.find((c) => c.code === channelCode);
  const min = Math.max(detail.min_payout, channel?.min ?? 0);
  const max = Math.min(detail.wallet.available, channel?.max ?? Infinity);
  const isWallet = channel?.category === "EWALLET";

  if (!detail.enabled) {
    return (
      <Card as="aside" className="p-5 text-sm text-muted">
        Withdrawals are not available right now.
      </Card>
    );
  }

  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const form = new FormData(e.currentTarget);
    setPending(true);
    setError(null);
    setFields({});
    setNotice(null);
    try {
      const { payout } = await walletApi.withdraw({
        amount: Number(amount),
        channel_code: channelCode,
        account_number: String(form.get("account_number") ?? "").replace(/[\s-]/g, ""),
        account_holder_name: String(form.get("account_holder_name") ?? ""),
      });
      setAmount("");
      setNotice(
        payout.status === "failed"
          ? `The withdrawal was refused (${payout.failure_code}). The money is back in your balance.`
          : "Withdrawal requested.",
      );
      await onDone();
    } catch (err) {
      if (err instanceof ApiError) {
        setError(err.message);
        setFields(err.fields);
      } else setError("Could not reach the server");
    } finally {
      setPending(false);
    }
  }

  return (
    <Card as="aside" className="p-5 sm:p-6 lg:sticky lg:top-24">
      <h2 className="mb-1 font-semibold">Withdraw</h2>
      <p className="mb-5 text-sm text-muted">Sent through Xendit, usually within minutes.</p>
      {detail.wallet.available < min ? (
        <Alert tone="info">You can withdraw once your balance reaches {formatRupiah(min)}.</Alert>
      ) : (
        <form onSubmit={submit}>
          <FormError message={error} />
          {notice && (
            <Alert tone="success" className="mb-4">
              {notice}
            </Alert>
          )}
          <FormField label="Send to" error={fields.channel_code}>
            <select value={channelCode} onChange={(e) => setChannelCode(e.target.value)} className={selectClass}>
              <optgroup label="Bank">
                {detail.channels
                  .filter((c) => c.category === "BANK")
                  .map((c) => (
                    <option key={c.code} value={c.code}>
                      {c.name}
                    </option>
                  ))}
              </optgroup>
              <optgroup label="E-wallet">
                {detail.channels
                  .filter((c) => c.category === "EWALLET")
                  .map((c) => (
                    <option key={c.code} value={c.code}>
                      {c.name}
                    </option>
                  ))}
              </optgroup>
            </select>
          </FormField>
          <Field
            label={isWallet ? "Phone number" : "Account number"}
            name="account_number"
            inputMode="numeric"
            autoComplete="off"
            required
            placeholder={isWallet ? "08xxxxxxxxxx" : "1234567890"}
            error={fields.account_number}
          />
          <Field
            label="Account holder name"
            name="account_holder_name"
            required
            maxLength={100}
            placeholder="Exactly as registered at the bank"
            error={fields.account_holder_name}
          />
          <FormField
            label={
              <>
                Amount
                <button
                  type="button"
                  onClick={() => setAmount(String(max))}
                  className="text-xs font-semibold text-brand-text hover:underline"
                >
                  Use max {formatRupiah(max)}
                </button>
              </>
            }
            hint={`Minimum ${formatRupiah(min)}.`}
            error={fields.amount}
          >
            <input
              type="number"
              inputMode="numeric"
              required
              min={min}
              max={max}
              step={1}
              value={amount}
              onChange={(e) => setAmount(e.target.value)}
              className={inputClass}
            />
          </FormField>
          <SubmitButton pending={pending}>Withdraw</SubmitButton>
        </form>
      )}
    </Card>
  );
}
