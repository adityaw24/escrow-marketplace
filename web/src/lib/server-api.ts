import "server-only";

import type { Listing, Page } from "./api";

// Server Components call the Go API from the server, at its own address (API_ORIGIN, the
// one Vercel passes /api on to) with the secret that opens it; otherwise at the public URL.
const API_URL = process.env.API_ORIGIN ?? process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8080";
const init: RequestInit = process.env.PROXY_SECRET
  ? { headers: { "X-Proxy-Secret": process.env.PROXY_SECRET } }
  : {};

export async function searchListings(params: URLSearchParams): Promise<Page<Listing>> {
  const res = await fetch(`${API_URL}/api/v1/listings?${params}`, init);
  if (!res.ok) throw new Error(`Listing search failed with status ${res.status}`);
  return res.json();
}

/** Returns null when the listing does not exist or is not active. */
export async function getListing(id: string): Promise<Listing | null> {
  const res = await fetch(`${API_URL}/api/v1/listings/${encodeURIComponent(id)}`, init);
  if (res.status === 404) return null;
  if (!res.ok) throw new Error(`Loading listing failed with status ${res.status}`);
  return (await res.json()).listing;
}
