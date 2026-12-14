import Link from "next/link";

export function SiteHeader() {
  return (
    <header className="border-b border-black/10 dark:border-white/15">
      <nav className="mx-auto flex w-full max-w-5xl items-center gap-6 px-4 py-3 text-sm">
        <Link href="/" className="font-semibold">
          Escrow Marketplace
        </Link>
        <Link href="/listings" className="opacity-80 hover:opacity-100">
          Browse services
        </Link>
        <Link href="/orders" className="ml-auto opacity-80 hover:opacity-100">
          Orders
        </Link>
        <Link href="/dashboard" className="opacity-80 hover:opacity-100">
          Dashboard
        </Link>
      </nav>
    </header>
  );
}
