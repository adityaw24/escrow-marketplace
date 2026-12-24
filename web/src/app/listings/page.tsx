import { Suspense } from "react";

import { selectClass } from "@/components/form";
import { SearchIcon, ShieldIcon } from "@/components/icons";
import { ListingCard } from "@/components/listing-card";
import { Button, ButtonLink, EmptyState, Loading, Page, cn } from "@/components/ui";
import { categoryStyle } from "@/lib/category-style";
import { CATEGORIES } from "@/lib/format";
import { searchListings } from "@/lib/server-api";

type SearchParams = Record<string, string | string[] | undefined>;

export const metadata = { title: "Browse services · Escrow Marketplace" };

export default function ListingsPage({ searchParams }: PageProps<"/listings">) {
  return (
    <Page width="xl">
      <header className="relative mb-8 overflow-hidden rounded-3xl border border-line bg-surface px-6 py-10 sm:px-10 sm:py-12">
        <div aria-hidden className="bg-glow absolute inset-0" />
        <div aria-hidden className="bg-grid absolute inset-0" />
        <div className="relative max-w-2xl">
          <p className="flex items-center gap-2 text-xs font-bold tracking-widest text-brand-text uppercase">
            <ShieldIcon size={13} />
            Escrow on every order
          </p>
          <h1 className="mt-3 text-3xl font-extrabold tracking-tight text-balance sm:text-5xl">Browse services</h1>
          <p className="mt-3 text-muted sm:text-lg">
            Every order is paid into escrow and released only when you accept the work.
          </p>
        </div>
      </header>
      <Suspense fallback={<Loading label="Loading services…" />}>
        {searchParams.then((sp) => (
          <Results params={sp} />
        ))}
      </Suspense>
    </Page>
  );
}

function first(v: string | string[] | undefined): string {
  return (Array.isArray(v) ? v[0] : v) ?? "";
}

async function Results({ params }: { params: SearchParams }) {
  const q = first(params.q);
  const category = first(params.category);
  const page = Math.max(1, Number(first(params.page)) || 1);

  const query = new URLSearchParams({ page: String(page), page_size: "12" });
  if (q) query.set("q", q);
  if (category) query.set("category", category);

  let result;
  try {
    result = await searchListings(query);
  } catch {
    return <EmptyState title="Could not load services" description="Please try again in a moment." />;
  }

  const lastPage = Math.max(1, Math.ceil(result.total / result.page_size));
  const pageHref = (p: number) => {
    const next = new URLSearchParams(query);
    next.set("page", String(p));
    next.delete("page_size");
    return `/listings?${next}`;
  };

  return (
    <>
      <form
        action="/listings"
        className="mb-6 flex flex-col gap-3 rounded-2xl border border-line bg-surface p-3 shadow-lg shadow-indigo-950/5 sm:flex-row"
      >
        <label className="relative flex-1">
          <span className="sr-only">Search services</span>
          <SearchIcon className="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-faint" />
          <input
            name="q"
            defaultValue={q}
            placeholder="Search for logo design, website, copywriting…"
            maxLength={100}
            className="h-10 w-full rounded-lg bg-transparent pr-3 pl-9 text-sm placeholder:text-faint focus:outline-none"
          />
        </label>
        <label className="sm:w-48">
          <span className="sr-only">Category</span>
          <select name="category" defaultValue={category} className={selectClass}>
            <option value="">All categories</option>
            {CATEGORIES.map((c) => (
              <option key={c.value} value={c.value}>
                {c.label}
              </option>
            ))}
          </select>
        </label>
        <Button type="submit">Search</Button>
      </form>

      <div className="mb-6 flex flex-wrap items-center gap-2">
        {[{ value: "", label: "All" }, ...CATEGORIES].map((c) => {
          const active = category === c.value;
          const params = new URLSearchParams();
          if (q) params.set("q", q);
          if (c.value) params.set("category", c.value);
          return (
            <a
              key={c.value || "all"}
              href={`/listings${params.size ? `?${params}` : ""}`}
              aria-current={active ? "page" : undefined}
              className={cn(
                "inline-flex items-center gap-2 rounded-full border px-3.5 py-1.5 text-sm font-medium transition",
                active
                  ? "border-transparent bg-brand text-brand-fg shadow-sm"
                  : "border-line bg-surface text-muted hover:border-brand/40 hover:text-fg",
              )}
            >
              {c.value && (
                <span
                  className={cn(
                    "grid size-5 place-items-center rounded-full bg-gradient-to-br text-white",
                    categoryStyle(c.value).gradient,
                  )}
                >
                  {categoryStyle(c.value).icon(10)}
                </span>
              )}
              {c.label}
            </a>
          );
        })}
        <p className="ml-auto text-sm text-muted">
          <span className="font-semibold text-fg">{result.total}</span> {result.total === 1 ? "service" : "services"}{" "}
          found
        </p>
      </div>

      {result.items.length === 0 ? (
        <EmptyState
          icon={<SearchIcon size={20} />}
          title="No services match your search"
          description="Try a different keyword or category."
          action={
            (q || category) && (
              <ButtonLink href="/listings" variant="secondary">
                Clear filters
              </ButtonLink>
            )
          }
        />
      ) : (
        <div className="grid gap-5 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
          {result.items.map((l) => (
            <ListingCard key={l.id} listing={l} />
          ))}
        </div>
      )}

      {lastPage > 1 && (
        <nav className="mt-10 flex items-center justify-center gap-3 text-sm" aria-label="Pagination">
          {page > 1 && (
            <ButtonLink href={pageHref(page - 1)} variant="secondary" size="sm">
              Previous
            </ButtonLink>
          )}
          <span className="px-2 text-muted">
            Page {page} of {lastPage}
          </span>
          {page < lastPage && (
            <ButtonLink href={pageHref(page + 1)} variant="secondary" size="sm">
              Next
            </ButtonLink>
          )}
        </nav>
      )}
    </>
  );
}
