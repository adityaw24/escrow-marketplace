"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";

import { ApiError, authApi, type User } from "@/lib/api";

export default function DashboardPage() {
  const router = useRouter();
  const [user, setUser] = useState<User | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    authApi
      .me()
      .then(({ user }) => setUser(user))
      .catch((err) => {
        if (err instanceof ApiError && err.status === 401) router.replace("/login");
        else setError("Could not load your account. Is the API running?");
      });
  }, [router]);

  async function logout() {
    await authApi.logout();
    router.replace("/login");
  }

  if (error) return <main className="p-8 text-red-600">{error}</main>;
  if (!user) return <main className="p-8 text-sm opacity-60">Loading…</main>;

  return (
    <main className="mx-auto w-full max-w-3xl px-4 py-12">
      <div className="mb-8 flex items-center justify-between">
        <h1 className="text-2xl font-semibold">Hi, {user.name}</h1>
        <button onClick={logout} className="rounded-md border border-black/15 px-3 py-1.5 text-sm dark:border-white/20">
          Log out
        </button>
      </div>
      <dl className="grid grid-cols-[8rem_1fr] gap-y-2 rounded-xl border border-black/10 p-6 text-sm dark:border-white/15">
        <dt className="opacity-60">Email</dt>
        <dd>{user.email}</dd>
        <dt className="opacity-60">Role</dt>
        <dd className="capitalize">{user.role}</dd>
        <dt className="opacity-60">Member since</dt>
        <dd>{new Date(user.created_at).toLocaleDateString("id-ID")}</dd>
      </dl>
      <Link
        href={user.role === "seller" ? "/dashboard/listings" : "/listings"}
        className="mt-8 inline-block rounded-md bg-emerald-600 px-4 py-2 font-medium text-white hover:bg-emerald-700"
      >
        {user.role === "seller" ? "Manage my services" : "Browse services"}
      </Link>
      <Link href="/orders" className="ml-3 mt-8 inline-block rounded-md border border-black/15 px-4 py-2 font-medium dark:border-white/20">
        My orders
      </Link>
      {user.role === "admin" && (
        <Link
          href="/admin"
          className="ml-3 mt-8 inline-block rounded-md border border-black/15 px-4 py-2 font-medium dark:border-white/20"
        >
          Admin dashboard
        </Link>
      )}
      {user.role === "seller" && (
        <Link
          href="/dashboard/wallet"
          className="ml-3 mt-8 inline-block rounded-md border border-black/15 px-4 py-2 font-medium dark:border-white/20"
        >
          Wallet and payouts
        </Link>
      )}
    </main>
  );
}
