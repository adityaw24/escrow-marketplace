"use client";

import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState } from "react";

import { BriefcaseIcon } from "@/components/icons";
import { ListingForm } from "@/components/listing-form";
import {
  Alert,
  Badge,
  Button,
  ButtonLink,
  Card,
  EmptyState,
  Loading,
  Page,
  PageHeader,
  PageMessage,
} from "@/components/ui";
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
  const [adding, setAdding] = useState(false);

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
        else setState({ kind: "error", message: "Could not load your services. Please try again in a moment." });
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

  if (state.kind === "loading")
    return (
      <Page width="lg">
        <Loading />
      </Page>
    );
  if (state.kind === "error") return <PageMessage title="Something went wrong">{state.message}</PageMessage>;
  if (state.kind === "not-seller")
    return (
      <Page width="md">
        <EmptyState
          icon={<BriefcaseIcon size={20} />}
          title="Only seller accounts can offer services"
          description="Register a seller account to publish your own services."
          action={<ButtonLink href="/listings">Browse services instead</ButtonLink>}
        />
      </Page>
    );

  return (
    <Page width="lg">
      <PageHeader
        back={{ href: "/dashboard", label: "Dashboard" }}
        title="My services"
        description="Buyers see active services in the marketplace. Pause one to hide it for a while."
        actions={!adding && <Button onClick={() => setAdding(true)}>Add a service</Button>}
      />

      {adding && (
        <section className="mb-10">
          <h2 className="mb-3 font-semibold">New service</h2>
          <ListingForm
            submitLabel="Publish service"
            onCancel={() => setAdding(false)}
            onSubmit={async (input) => {
              await listingsApi.create(input);
              setAdding(false);
              await reload();
            }}
          />
        </section>
      )}

      {actionError && (
        <Alert tone="danger" className="mb-4">
          {actionError}
        </Alert>
      )}

      {state.listings.length === 0 ? (
        !adding && (
          <EmptyState
            icon={<BriefcaseIcon size={20} />}
            title="You have no services yet"
            description="Describe what you offer, set a price and a delivery time."
            action={<Button onClick={() => setAdding(true)}>Add your first service</Button>}
          />
        )
      ) : (
        <ul className="space-y-3">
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
              <Card as="li" key={l.id} className="flex flex-wrap items-center gap-4 p-5">
                <div className="min-w-0 flex-1 basis-64">
                  <div className="mb-1.5 flex flex-wrap items-center gap-2">
                    <Badge tone={l.status === "active" ? "success" : "warning"} dot>
                      {l.status === "active" ? "Active" : "Paused"}
                    </Badge>
                    <span className="text-xs text-muted">{categoryLabel(l.category)}</span>
                  </div>
                  <p className="truncate font-semibold">{l.title}</p>
                  <p className="mt-0.5 text-sm text-muted">
                    <span className="font-semibold text-fg tabular-nums">{formatRupiah(l.price)}</span> ·{" "}
                    {l.delivery_days} days delivery
                  </p>
                </div>
                <div className="flex flex-wrap gap-2">
                  {l.status === "active" && (
                    <ButtonLink href={`/listings/${l.id}`} variant="ghost" size="sm">
                      View
                    </ButtonLink>
                  )}
                  <Button variant="secondary" size="sm" onClick={() => setEditingId(l.id)}>
                    Edit
                  </Button>
                  <Button
                    variant="secondary"
                    size="sm"
                    onClick={() =>
                      runAction(() => listingsApi.update(l.id, { status: l.status === "active" ? "paused" : "active" }))
                    }
                  >
                    {l.status === "active" ? "Pause" : "Activate"}
                  </Button>
                  <Button
                    variant="danger"
                    size="sm"
                    onClick={() => {
                      if (confirm(`Archive "${l.title}"? Buyers will no longer see it, and this cannot be undone.`))
                        runAction(() => listingsApi.archive(l.id));
                    }}
                  >
                    Archive
                  </Button>
                </div>
              </Card>
            ),
          )}
        </ul>
      )}
    </Page>
  );
}
