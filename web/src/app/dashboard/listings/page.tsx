"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState } from "react";

import { ListingForm } from "@/components/listing-form";
import { ApiError, authApi, listingsApi, type Listing } from "@/lib/api";
import { categoryLabel, formatRupiah } from "@/lib/format";

type State =
  | { kind: "loading" }
  | { kind: "not-seller" }
  | { kind: "error"; message: string }
  | { kind: "ready"; listings: Listing[] };

export default function SellerListingsPage() {
  const router = useRouter();
  const [state, setState] = useState<State>({ kind: "loading" });
  const [editingId, setEditingId] = useState<string | null>(null);
  const [actionError, setActionError] = useState<string | null>(null);

  const reload = useCallback(async () => {
    const { items } = await listingsApi.mine();
    setState({ kind: "ready", listings: items });
  }, []);

  useEffect(() => {
    authApi
      .me()
      .then(({ user }) => (user.role === "seller" ? reload() : setState({ kind: "not-seller" })))
      .catch((err) => {
        if (err instanceof ApiError && err.status === 401) router.replace("/login");
        else setState({ kind: "error", message: "Could not load your listings. Is the API running?" });
      });
  }, [router, reload]);

  async function runAction(action: () => Promise<unknown>) {
    setActionError(null);
    try {
      await action();
      await reload();
    } catch (err) {
      setActionError(err instanceof ApiError ? err.message : "Could not reach the server");
    }
  }

  if (state.kind === "loading") return <main className="p-8 text-sm opacity-60">Loading…</main>;
  if (state.kind === "error") return <main className="p-8 text-red-600">{state.message}</main>;
  if (state.kind === "not-seller")
    return (
      <main className="mx-auto w-full max-w-3xl px-4 py-12">
        <p>Only seller accounts can offer services.</p>
        <Link href="/listings" className="text-emerald-700 underline dark:text-emerald-400">
          Browse services instead
        </Link>
      </main>
    );

  return (
    <main className="mx-auto w-full max-w-4xl px-4 py-10">
      <h1 className="mb-6 text-2xl font-semibold">My services</h1>

      <section className="mb-10">
        <h2 className="mb-3 font-medium">Add a new service</h2>
        <ListingForm submitLabel="Publish service" onSubmit={async (input) => {
          await listingsApi.create(input);
          await reload();
        }} />
      </section>

      {actionError && (
        <p role="alert" className="mb-4 rounded-md bg-red-50 px-3 py-2 text-sm text-red-700 dark:bg-red-950 dark:text-red-300">
          {actionError}
        </p>
      )}

      {state.listings.length === 0 ? (
        <p className="opacity-70">You have no services yet.</p>
      ) : (
        <ul className="space-y-4">
          {state.listings.map((l) =>
            editingId === l.id ? (
              <li key={l.id}>
                <ListingForm
                  initial={l}
                  submitLabel="Save changes"
                  onCancel={() => setEditingId(null)}
                  onSubmit={async (input) => {
                    await listingsApi.update(l.id, input);
                    setEditingId(null);
                    await reload();
                  }}
                />
              </li>
            ) : (
              <li key={l.id} className="flex flex-wrap items-center gap-4 rounded-xl border border-black/10 p-5 dark:border-white/15">
                <div className="min-w-0 flex-1">
                  <div className="mb-1 flex items-center gap-2 text-xs">
                    <span className={l.status === "active" ? "text-emerald-700 dark:text-emerald-400" : "text-amber-700 dark:text-amber-400"}>
                      ● {l.status === "active" ? "Active" : "Paused"}
                    </span>
                    <span className="opacity-60">{categoryLabel(l.category)}</span>
                  </div>
                  <p className="truncate font-medium">{l.title}</p>
                  <p className="text-sm opacity-70">
                    {formatRupiah(l.price)} · {l.delivery_days} days
                  </p>
                </div>
                <div className="flex gap-2 text-sm">
                  {l.status === "active" && (
                    <Link href={`/listings/${l.id}`} className="rounded-md border border-black/15 px-3 py-1.5 dark:border-white/20">
                      View
                    </Link>
                  )}
                  <button onClick={() => setEditingId(l.id)} className="rounded-md border border-black/15 px-3 py-1.5 dark:border-white/20">
                    Edit
                  </button>
                  <button
                    onClick={() => runAction(() => listingsApi.update(l.id, { status: l.status === "active" ? "paused" : "active" }))}
                    className="rounded-md border border-black/15 px-3 py-1.5 dark:border-white/20"
                  >
                    {l.status === "active" ? "Pause" : "Activate"}
                  </button>
                  <button
                    onClick={() => {
                      if (confirm(`Archive "${l.title}"? Buyers will no longer see it, and this cannot be undone.`))
                        runAction(() => listingsApi.archive(l.id));
                    }}
                    className="rounded-md border border-red-300 px-3 py-1.5 text-red-700 dark:border-red-800 dark:text-red-400"
                  >
                    Archive
                  </button>
                </div>
              </li>
            ),
          )}
        </ul>
      )}
    </main>
  );
}
