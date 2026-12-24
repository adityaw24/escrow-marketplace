"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";

import { cn } from "./ui";

const LINKS = [
  { href: "/listings", label: "Browse" },
  { href: "/orders", label: "Orders" },
  { href: "/dashboard", label: "Dashboard" },
];

/** Header links; pass pathname={null} for the static fallback with no active link. */
export function NavLinks({ pathname }: { pathname?: string | null }) {
  return pathname === null ? <Links current="" /> : <CurrentLinks />;
}

function CurrentLinks() {
  return <Links current={usePathname()} />;
}

function Links({ current }: { current: string }) {
  const active = (href: string) => current === href || current.startsWith(`${href}/`);
  return (
    <>
      {LINKS.map((l) => (
        <Link
          key={l.href}
          href={l.href}
          aria-current={active(l.href) ? "page" : undefined}
          className={cn(
            "rounded-lg px-3 py-1.5 text-sm font-medium transition-colors",
            active(l.href) ? "bg-brand text-brand-fg shadow-sm" : "text-muted hover:bg-subtle hover:text-fg",
          )}
        >
          {l.label}
        </Link>
      ))}
    </>
  );
}
