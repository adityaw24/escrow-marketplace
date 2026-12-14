"use client";

import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";

import { Loading, Page, PageMessage } from "@/components/ui";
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
  if (access === "checking")
    return (
      <Page width="xl">
        <Loading />
      </Page>
    );
  if (access === "forbidden")
    return (
      <PageMessage title="This page is for administrators">
        Log in with an admin account to see the admin dashboard.
      </PageMessage>
    );
  if (access === "error")
    return <PageMessage title="Could not reach the API">Please try again in a moment.</PageMessage>;
  return null;
}
