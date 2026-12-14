"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState, type FormEvent } from "react";

import { AuthCard, Field, FormError, SubmitButton } from "@/components/form";
import { ApiError, authApi } from "@/lib/api";

export default function RegisterPage() {
  const router = useRouter();
  const [error, setError] = useState<string | null>(null);
  const [pending, setPending] = useState(false);

  async function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const form = new FormData(e.currentTarget);
    const email = String(form.get("email"));
    const password = String(form.get("password"));
    setPending(true);
    setError(null);
    try {
      await authApi.register({
        email,
        password,
        name: String(form.get("name")),
        role: form.get("role") === "seller" ? "seller" : "buyer",
      });
      await authApi.login({ email, password });
      router.push("/dashboard");
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Could not reach the server");
      setPending(false);
    }
  }

  return (
    <AuthCard title="Create an account">
      <form onSubmit={onSubmit}>
        <FormError message={error} />
        <Field label="Name" name="name" autoComplete="name" minLength={2} maxLength={100} required />
        <Field label="Email" name="email" type="email" autoComplete="email" required />
        <Field
          label="Password (min. 8 characters)"
          name="password"
          type="password"
          autoComplete="new-password"
          minLength={8}
          maxLength={72}
          required
        />
        <fieldset className="mb-6 text-sm">
          <legend className="mb-1 font-medium">I want to</legend>
          <label className="mr-6 inline-flex items-center gap-2">
            <input type="radio" name="role" value="buyer" defaultChecked /> Buy services
          </label>
          <label className="inline-flex items-center gap-2">
            <input type="radio" name="role" value="seller" /> Sell services
          </label>
        </fieldset>
        <SubmitButton pending={pending}>Register</SubmitButton>
      </form>
      <p className="mt-6 text-sm">
        Already have an account?{" "}
        <Link href="/login" className="font-medium text-emerald-700 underline dark:text-emerald-400">
          Log in
        </Link>
      </p>
    </AuthCard>
  );
}
