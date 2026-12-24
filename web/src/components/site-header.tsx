import Link from "next/link";
import { Suspense } from "react";

import { AuthButtons } from "./auth-buttons";
import { ShieldIcon } from "./icons";
import { NavLinks } from "./nav-links";
import { ThemeToggle } from "./theme-toggle";

export function SiteHeader() {
  return (
    <header className="sticky top-0 z-30 border-b border-line bg-page/80 backdrop-blur-lg">
      <nav className="mx-auto flex h-16 w-full max-w-7xl items-center gap-1 px-4 sm:gap-2 sm:px-6 lg:px-8">
        <Link href="/" className="group mr-auto flex items-center gap-2.5 font-bold tracking-tight">
          <span className="grid size-9 place-items-center rounded-xl bg-gradient-to-br from-indigo-500 to-violet-600 text-white shadow-md shadow-indigo-500/30 transition-transform group-hover:-rotate-6">
            <ShieldIcon size={17} />
          </span>
          <span className="hidden leading-tight sm:block">
            Escrow Marketplace
            <span className="block text-[11px] font-medium text-faint">Pay safely, hire confidently</span>
          </span>
        </Link>
        {/* The active link depends on the URL, so it renders after the static shell. */}
        <div className="hidden items-center gap-1 rounded-xl border border-line bg-surface/70 p-1 md:flex">
          <Suspense fallback={<NavLinks pathname={null} />}>
            <NavLinks />
          </Suspense>
        </div>
        <ThemeToggle />
        <span aria-hidden className="mx-1 hidden h-6 w-px bg-line sm:block" />
        <Suspense fallback={<span aria-hidden className="h-9 w-20 rounded-lg bg-subtle sm:w-36" />}>
          <AuthButtons />
        </Suspense>
      </nav>
    </header>
  );
}
