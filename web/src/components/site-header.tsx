import Link from "next/link";
import { Suspense } from "react";

import { ShieldIcon } from "./icons";
import { NavLinks } from "./nav-links";

export function SiteHeader() {
  return (
    <header className="sticky top-0 z-30 border-b border-line bg-surface/85 backdrop-blur supports-[backdrop-filter]:bg-surface/70">
      <nav className="mx-auto flex h-16 w-full max-w-6xl items-center gap-1 px-4 sm:gap-2 sm:px-6">
        <Link href="/" className="mr-auto flex items-center gap-2 font-bold tracking-tight">
          <span className="grid size-8 place-items-center rounded-lg bg-brand text-brand-fg">
            <ShieldIcon size={16} />
          </span>
          <span className="hidden sm:inline">Escrow Marketplace</span>
        </Link>
        {/* The active link depends on the URL, so it renders after the static shell. */}
        <Suspense fallback={<NavLinks pathname={null} />}>
          <NavLinks />
        </Suspense>
      </nav>
    </header>
  );
}
