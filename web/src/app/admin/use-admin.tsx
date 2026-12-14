"use client";

import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";

import { ApiError, authApi } from "@/lib/api";

export type Access = "checking" | "admin" | "forbidden" | "error";

/** Checks the session belongs to an admin. The API enforces this too; this only picks what to render. */
export function useAdmin(): Access {
  const router = useRouter();
  const [access, setAccess] = useState<Access>("checking");
  useEffect(() => {
    authApi
      .me()
      .then(({ user }) => setAccess(user.role === "admin" ? "admin" : "forbidden"))
      .catch((err) => {
        if (err instanceof ApiError && err.status === 401) router.replace("/login");
        else setAccess("error");
      });
  }, [router]);
  return access;
}

export function AccessMessage({ access }: { access: Access }) {
  if (access === "checking") return <p className="p-8 text-sm opacity-60">Loading…</p>;
  if (access === "forbidden") return <p className="p-8">This page is for administrators.</p>;
  if (access === "error") return <p className="p-8 text-red-600">Could not reach the API. Is it running?</p>;
  return null;
}
