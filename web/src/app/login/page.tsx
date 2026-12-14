"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState, type FormEvent } from "react";

import { AuthCard, Field, FormError, SubmitButton } from "@/components/form";
import { ApiError, authApi } from "@/lib/api";

export default function LoginPage() {
  const router = useRouter();
  const [error, setError] = useState<string | null>(null);
  const [pending, setPending] = useState(false);

  async function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const form = new FormData(e.currentTarget);
    setPending(true);
    setError(null);
    try {
      await authApi.login({
        email: String(form.get("email")),
        password: String(form.get("password")),
      });
      router.push("/dashboard");
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Could not reach the server");
      setPending(false);
    }
  }

  return (
    <AuthCard title="Log in">
      <form onSubmit={onSubmit}>
        <FormError message={error} />
        <Field label="Email" name="email" type="email" autoComplete="email" required />
        <Field label="Password" name="password" type="password" autoComplete="current-password" required />
        <SubmitButton pending={pending}>Log in</SubmitButton>
      </form>
      <p className="mt-6 text-sm">
        No account yet?{" "}
        <Link href="/register" className="font-medium text-emerald-700 underline dark:text-emerald-400">
          Register
        </Link>
      </p>
    </AuthCard>
  );
}
