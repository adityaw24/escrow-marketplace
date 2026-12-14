import type { Metadata } from "next";
import { Suspense } from "react";

import { AuthCard } from "@/components/form";
import { Loading } from "@/components/ui";

import { VerifyView } from "./verify-view";

export const metadata: Metadata = { title: "Confirm your email" };

/** Where the link in the verification email lands: /verify-email?token=... */
export default function VerifyEmailPage({ searchParams }: PageProps<"/verify-email">) {
  return (
    <AuthCard title="Confirm your email" description="One last step before you can use your account.">
      <Suspense fallback={<Loading />}>
        {searchParams.then((sp) => (
          <VerifyView token={typeof sp.token === "string" ? sp.token : ""} />
        ))}
      </Suspense>
    </AuthCard>
  );
}
