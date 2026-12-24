"use client";

import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useEffect, useState } from "react";

import { authApi, type User } from "@/lib/api";
import { getSessionUser, onSessionChange } from "@/lib/session";

import { buttonClass, cn } from "./ui";

/** Header account area: Log in / Sign up when signed out, the user and Log out when signed in. */
export function AuthButtons() {
  const pathname = usePathname();
  const router = useRouter();
  // undefined: still checking; null: signed out.
  const [user, setUser] = useState<User | null | undefined>(undefined);

  // Ask once; login and logout (here or in another tab) push updates.
  useEffect(() => {
    let cancelled = false;
    getSessionUser().then((u) => !cancelled && setUser(u));
    const off = onSessionChange(setUser);
    return () => {
      cancelled = true;
      off();
    };
  }, []);

  async function logout() {
    try {
      await authApi.logout();
    } finally {
      setUser(null);
      router.push("/login");
    }
  }

  if (user === undefined) return <span aria-hidden className="h-9 w-20 animate-pulse rounded-lg bg-subtle sm:w-36" />;

  if (user === null)
    return (
      <div className="flex items-center gap-2">
        <Link
          href="/login"
          className={buttonClass({ variant: "ghost", size: "sm", className: "h-9 px-3" })}
          aria-current={pathname === "/login" ? "page" : undefined}
        >
          Log in
        </Link>
        <Link
          href="/register"
          className={buttonClass({ size: "sm", className: "hidden h-9 px-3.5 shadow-md shadow-indigo-500/25 sm:inline-flex" })}
        >
          Sign up
        </Link>
      </div>
    );

  return (
    <div className="flex items-center gap-1.5">
      <Link
        href="/dashboard"
        title={user.email}
        className="flex items-center gap-2 rounded-xl py-1 pr-1 pl-1 transition-colors hover:bg-subtle sm:pr-3"
      >
        <span className="grid size-8 place-items-center rounded-full bg-gradient-to-br from-indigo-500 to-fuchsia-500 text-sm font-bold text-white">
          {user.name.slice(0, 1).toUpperCase()}
        </span>
        <span className="hidden max-w-32 truncate text-sm font-medium lg:block">{user.name}</span>
      </Link>
      <button
        type="button"
        onClick={logout}
        className={cn(buttonClass({ variant: "ghost", size: "sm", className: "hidden h-9 px-3 sm:inline-flex" }))}
      >
        Log out
      </button>
    </div>
  );
}
