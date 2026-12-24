"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";

import { BriefcaseIcon, InboxIcon, SearchIcon } from "./icons";
import { cn } from "./ui";

const LINKS = [
  { href: "/listings", label: "Browse", icon: SearchIcon },
  { href: "/orders", label: "Orders", icon: InboxIcon },
  { href: "/dashboard", label: "Dashboard", icon: BriefcaseIcon },
];

/** Bottom tab bar on phones, where the header has no room for the links. */
export function MobileNav() {
  const pathname = usePathname();
  return (
    <nav
      aria-label="Main"
      className="fixed inset-x-0 bottom-0 z-30 border-t border-line bg-page/90 pb-[env(safe-area-inset-bottom)] backdrop-blur-lg md:hidden"
    >
      <ul className="mx-auto grid max-w-md grid-cols-3">
        {LINKS.map(({ href, label, icon: Icon }) => {
          const active = pathname === href || pathname.startsWith(`${href}/`);
          return (
            <li key={href}>
              <Link
                href={href}
                aria-current={active ? "page" : undefined}
                className={cn(
                  "flex flex-col items-center gap-1 py-2.5 text-[11px] font-semibold transition-colors",
                  active ? "text-brand-text" : "text-muted hover:text-fg",
                )}
              >
                <span
                  className={cn(
                    "grid h-7 w-12 place-items-center rounded-full transition-colors",
                    active && "bg-brand-soft",
                  )}
                >
                  <Icon size={18} />
                </span>
                {label}
              </Link>
            </li>
          );
        })}
      </ul>
    </nav>
  );
}
