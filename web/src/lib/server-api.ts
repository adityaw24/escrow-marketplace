import "server-only";

import type { Listing, Page } from "./api";

// Server Components call the Go API from the server. API_URL can point to a
// private address (for example an internal network name); otherwise the public URL is used.
const API_URL = process.env.API_URL ?? process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8080";

export async function searchListings(params: URLSearchParams): Promise<Page<Listing>> {
  const res = await fetch(`${API_URL}/api/v1/listings?${params}`);
  if (!res.ok) throw new Error(`Listing search failed with status ${res.status}`);
  return res.json();
}

/** Returns null when the listing does not exist or is not active. */
export async function getListing(id: string): Promise<Listing | null> {
  const res = await fetch(`${API_URL}/api/v1/listings/${encodeURIComponent(id)}`);
  if (res.status === 404) return null;
  if (!res.ok) throw new Error(`Loading listing failed with status ${res.status}`);
  return (await res.json()).listing;
}
