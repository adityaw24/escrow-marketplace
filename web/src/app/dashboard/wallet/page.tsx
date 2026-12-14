"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState, type FormEvent } from "react";

import { Field, FieldError, FormError, SubmitButton, inputClass } from "@/components/form";
import {
  ApiError,
  authApi,
  walletApi,
  type LedgerEntry,
  type PayoutStatus,
  type WalletDetail,
} from "@/lib/api";
import { formatDateTime, formatRupiah } from "@/lib/format";

type State =
  | { kind: "loading" }
  | { kind: "not-seller" }
  | { kind: "error"; message: string }
  | { kind: "ready"; detail: WalletDetail; entries: LedgerEntry[] };

const PAYOUT_STATUS: Record<PayoutStatus, { label: string; className: string }> = {
  pending: { label: "Sending", className: "bg-amber-100 text-amber-800 dark:bg-amber-950 dark:text-amber-300" },
  processing: { label: "On its way", className: "bg-sky-100 text-sky-800 dark:bg-sky-950 dark:text-sky-300" },
  succeeded: { label: "Arrived", className: "bg-emerald-100 text-emerald-800 dark:bg-emerald-950 dark:text-emerald-300" },
  failed: { label: "Failed, refunded", className: "bg-red-100 text-red-800 dark:bg-red-950 dark:text-red-300" },
  reversed: { label: "Returned by bank", className: "bg-red-100 text-red-800 dark:bg-red-950 dark:text-red-300" },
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
        else setState({ kind: "error", message: "Could not load your wallet. Is the API running?" });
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

  if (state.kind === "loading") return <main className="p-8 text-sm opacity-60">Loading…</main>;
  if (state.kind === "error") return <main className="p-8 text-red-600">{state.message}</main>;
  if (state.kind === "not-seller")
    return (
      <main className="mx-auto w-full max-w-3xl px-4 py-12">
        <p>Only seller accounts have a wallet.</p>
        <Link href="/dashboard" className="text-emerald-700 underline dark:text-emerald-400">
          Back to dashboard
        </Link>
      </main>
    );

  const { detail, entries } = state;
  const { wallet } = detail;

  return (
    <main className="mx-auto w-full max-w-5xl px-4 py-10">
      <h1 className="mb-6 text-2xl font-semibold">Wallet</h1>

      <dl className="mb-10 grid grid-cols-2 gap-3 md:grid-cols-4">
        <Stat label="Available to withdraw" value={wallet.available} strong />
        <Stat label="In escrow" value={wallet.in_escrow} hint="Released when buyers accept your work" />
        <Stat label="On its way" value={wallet.in_transit} />
        <Stat label="Paid out" value={wallet.paid_out} />
      </dl>

      <div className="grid gap-10 md:grid-cols-[1fr_22rem]">
        <div className="space-y-10">
          <section>
            <h2 className="mb-3 font-medium">Withdrawals</h2>
            {detail.payouts.length === 0 ? (
              <p className="text-sm opacity-60">No withdrawals yet.</p>
            ) : (
              <ul className="divide-y divide-black/10 rounded-xl border border-black/10 dark:divide-white/15 dark:border-white/15">
                {detail.payouts.map((p) => {
                  const channel = detail.channels.find((c) => c.code === p.channel_code);
                  const status = PAYOUT_STATUS[p.status];
                  return (
                    <li key={p.id} className="flex flex-wrap items-center justify-between gap-2 p-4 text-sm">
                      <div>
                        <p className="font-medium">{formatRupiah(p.amount)}</p>
                        <p className="opacity-60">
                          {channel?.name ?? p.channel_code} {p.account_number} · {p.account_holder_name}
                        </p>
                        <p className="text-xs opacity-60">
                          {formatDateTime(p.created_at)}
                          {p.failure_code && ` · ${p.failure_code}`}
                        </p>
                      </div>
                      <span className={`rounded-full px-2.5 py-0.5 text-xs font-medium ${status.className}`}>
                        {status.label}
                      </span>
                    </li>
                  );
                })}
              </ul>
            )}
          </section>

          <section>
            <h2 className="mb-3 font-medium">History</h2>
            {entries.length === 0 ? (
              <p className="text-sm opacity-60">Money from completed orders shows up here.</p>
            ) : (
              <ul className="divide-y divide-black/10 rounded-xl border border-black/10 dark:divide-white/15 dark:border-white/15">
                {entries.map((e) => (
                  <li key={e.id} className="flex items-center justify-between gap-4 p-4 text-sm">
                    <div>
                      <p className="font-medium">{ENTRY_LABEL[e.kind] ?? e.kind}</p>
                      <p className="text-xs opacity-60">
                        {e.order_id ? (
                          <Link href={`/orders/${e.order_id}`} className="underline">
                            {e.order_title}
                          </Link>
                        ) : null}
                        {e.order_id ? " · " : ""}
                        {formatDateTime(e.created_at)}
                      </p>
                    </div>
                    <span className={e.amount > 0 ? "text-emerald-700 dark:text-emerald-400" : ""}>
                      {e.amount > 0 ? "+" : "−"}
                      {formatRupiah(Math.abs(e.amount))}
                    </span>
                  </li>
                ))}
              </ul>
            )}
          </section>
        </div>

        <WithdrawForm detail={detail} onDone={reload} />
      </div>
    </main>
  );
}

function Stat({ label, value, hint, strong }: { label: string; value: number; hint?: string; strong?: boolean }) {
  return (
    <div className="rounded-xl border border-black/10 p-4 dark:border-white/15">
      <dt className="text-xs opacity-60">{label}</dt>
      <dd className={`mt-1 text-lg ${strong ? "font-semibold text-emerald-700 dark:text-emerald-400" : "font-medium"}`}>
        {formatRupiah(value)}
      </dd>
      {hint && <p className="mt-1 text-xs opacity-60">{hint}</p>}
    </div>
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
      <aside className="h-fit rounded-xl border border-black/10 p-5 text-sm dark:border-white/15">
        Withdrawals are not available right now.
      </aside>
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
    <aside className="h-fit rounded-xl border border-black/10 p-5 dark:border-white/15">
      <h2 className="mb-4 font-medium">Withdraw</h2>
      {detail.wallet.available < min ? (
        <p className="text-sm opacity-70">
          You can withdraw once your balance reaches {formatRupiah(min)}.
        </p>
      ) : (
        <form onSubmit={submit}>
          <FormError message={error} />
          {notice && (
            <p role="status" className="mb-4 rounded-md bg-emerald-50 px-3 py-2 text-sm text-emerald-800 dark:bg-emerald-950 dark:text-emerald-300">
              {notice}
            </p>
          )}
          <label className="mb-4 block text-sm">
            <span className="mb-1 block font-medium">Send to</span>
            <select value={channelCode} onChange={(e) => setChannelCode(e.target.value)} className={inputClass}>
              <optgroup label="Bank">
                {detail.channels.filter((c) => c.category === "BANK").map((c) => (
                  <option key={c.code} value={c.code}>{c.name}</option>
                ))}
              </optgroup>
              <optgroup label="E-wallet">
                {detail.channels.filter((c) => c.category === "EWALLET").map((c) => (
                  <option key={c.code} value={c.code}>{c.name}</option>
                ))}
              </optgroup>
            </select>
            <FieldError message={fields.channel_code} />
          </label>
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
          <label className="mb-4 block text-sm">
            <span className="mb-1 flex items-baseline justify-between font-medium">
              Amount
              <button type="button" onClick={() => setAmount(String(max))} className="text-xs font-normal text-emerald-700 underline dark:text-emerald-400">
                Max {formatRupiah(max)}
              </button>
            </span>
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
            <FieldError message={fields.amount} />
          </label>
          <SubmitButton pending={pending}>Withdraw</SubmitButton>
        </form>
      )}
    </aside>
  );
}
