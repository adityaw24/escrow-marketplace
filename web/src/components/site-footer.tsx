import { site } from "@/lib/content";

// Cached so the year is read once per cache entry, not during every prerender
// (cacheComponents refuses an uncached new Date() in a Server Component).
export async function SiteFooter() {
  "use cache";
  const year = new Date().getFullYear();

  return (
    <footer className="mt-auto border-t border-line">
      <p className="mx-auto w-full max-w-7xl px-4 py-5 text-center text-xs text-faint sm:px-6 lg:px-8">
        © {year} {site.name}
      </p>
    </footer>
  );
}
