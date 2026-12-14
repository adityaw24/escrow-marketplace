import Link from "next/link";
import { Suspense } from "react";

import { inputClass } from "@/components/form";
import { ListingCard } from "@/components/listing-card";
import { CATEGORIES } from "@/lib/format";
import { searchListings } from "@/lib/server-api";

type SearchParams = Record<string, string | string[] | undefined>;

export const metadata = { title: "Browse services · Escrow Marketplace" };

export default function ListingsPage({ searchParams }: PageProps<"/listings">) {
  return (
    <main className="mx-auto w-full max-w-5xl px-4 py-10">
      <h1 className="mb-6 text-3xl font-semibold">Browse services</h1>
      <Suspense fallback={<p className="text-sm opacity-60">Loading services…</p>}>
        {searchParams.then((sp) => (
          <Results params={sp} />
        ))}
      </Suspense>
    </main>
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
    return <p className="text-red-600">Could not load services. Please try again later.</p>;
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
      <form action="/listings" className="mb-8 flex flex-wrap gap-3">
        <input name="q" defaultValue={q} placeholder="Search services…" maxLength={100} className={`${inputClass} max-w-sm`} />
        <select name="category" defaultValue={category} className={`${inputClass} w-auto`}>
          <option value="">All categories</option>
          {CATEGORIES.map((c) => (
            <option key={c.value} value={c.value}>
              {c.label}
            </option>
          ))}
        </select>
        <button className="rounded-md bg-emerald-600 px-4 py-2 font-medium text-white hover:bg-emerald-700">Search</button>
      </form>

      <p className="mb-4 text-sm opacity-60">
        {result.total} {result.total === 1 ? "service" : "services"} found
      </p>

      {result.items.length === 0 ? (
        <p className="rounded-xl border border-dashed border-black/15 p-10 text-center opacity-70 dark:border-white/20">
          No services match your search.
        </p>
      ) : (
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {result.items.map((l) => (
            <ListingCard key={l.id} listing={l} />
          ))}
        </div>
      )}

      {lastPage > 1 && (
        <nav className="mt-8 flex items-center justify-center gap-4 text-sm">
          {page > 1 && <Link href={pageHref(page - 1)} className="underline">Previous</Link>}
          <span className="opacity-60">
            Page {page} of {lastPage}
          </span>
          {page < lastPage && <Link href={pageHref(page + 1)} className="underline">Next</Link>}
        </nav>
      )}
    </>
  );
}
