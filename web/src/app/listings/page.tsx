import { Suspense } from "react";

import { selectClass } from "@/components/form";
import { SearchIcon } from "@/components/icons";
import { ListingCard } from "@/components/listing-card";
import { Button, ButtonLink, EmptyState, Loading, Page, PageHeader } from "@/components/ui";
import { CATEGORIES } from "@/lib/format";
import { searchListings } from "@/lib/server-api";

type SearchParams = Record<string, string | string[] | undefined>;

export const metadata = { title: "Browse services · Escrow Marketplace" };

export default function ListingsPage({ searchParams }: PageProps<"/listings">) {
  return (
    <Page width="xl">
      <PageHeader
        title="Browse services"
        description="Every order is paid into escrow and released only when you accept the work."
      />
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
        className="mb-6 flex flex-col gap-3 rounded-2xl border border-line bg-surface p-3 shadow-sm sm:flex-row"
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

      <p className="mb-4 text-sm text-muted">
        <span className="font-semibold text-fg">{result.total}</span> {result.total === 1 ? "service" : "services"}{" "}
        found
      </p>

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
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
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
