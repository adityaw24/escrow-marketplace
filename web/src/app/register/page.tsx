"use client";

import { useEffect, useState, type FormEvent, type ReactNode } from "react";

import { AuthCard, Field, FormError, SubmitButton } from "@/components/form";
import { ChatIcon, InboxIcon } from "@/components/icons";
import { TextLink } from "@/components/ui";
import { ResendVerification, WhatsAppCodeForm } from "@/components/verification";
import { ApiError, authApi, type VerifyVia } from "@/lib/api";
import { formatPhone } from "@/lib/format";

type Sent = { via: VerifyVia; email: string; phone: string | null };

export default function RegisterPage() {
  const [error, setError] = useState<string | null>(null);
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const [pending, setPending] = useState(false);
  const [phone, setPhone] = useState("");
  const [whatsAppOn, setWhatsAppOn] = useState(false);
  // Set once registered: the account works after the link or code is used.
  const [sent, setSent] = useState<Sent | null>(null);

  useEffect(() => {
    authApi
      .verificationMethods()
      .then((m) => setWhatsAppOn(m.whatsapp))
      .catch(() => setWhatsAppOn(false));
  }, []);

  const canChoose = whatsAppOn && phone.trim() !== "";

  async function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const form = new FormData(e.currentTarget);
    setPending(true);
    setError(null);
    setFieldErrors({});
    try {
      const { user, verify_via } = await authApi.register({
        email: String(form.get("email")).trim(),
        password: String(form.get("password")),
        name: String(form.get("name")),
        role: form.get("role") === "seller" ? "seller" : "buyer",
        phone: phone.trim() || undefined,
        verify_via: canChoose && form.get("verify_via") === "whatsapp" ? "whatsapp" : "email",
      });
      setSent({ via: verify_via, email: user.email, phone: user.phone });
    } catch (err) {
      if (err instanceof ApiError && Object.keys(err.fields).length > 0) setFieldErrors(err.fields);
      else setError(err instanceof ApiError ? err.message : "Could not reach the server");
    } finally {
      setPending(false);
    }
  }

  async function switchToEmail(email: string) {
    await authApi.resendVerification(email).catch(() => undefined);
    setSent((s) => s && { ...s, via: "email" });
  }

  if (sent?.via === "whatsapp" && sent.phone) {
    return (
      <AuthCard title="Check WhatsApp" description="Your account is created. Confirm your number to start.">
        <WhatsAppCodeForm email={sent.email} phone={formatPhone(sent.phone)} />
        <p className="mt-6 text-center text-sm text-muted">
          No WhatsApp message?{" "}
          <button
            type="button"
            onClick={() => switchToEmail(sent.email)}
            className="font-medium text-brand-text underline-offset-4 hover:underline"
          >
            Verify by email instead
          </button>
        </p>
      </AuthCard>
    );
  }

  if (sent) {
    return (
      <AuthCard title="Check your email" description="Your account is created. Confirm your address to start.">
        <div className="flex gap-4">
          <div className="grid size-11 shrink-0 place-items-center rounded-full bg-brand-soft text-brand-text">
            <InboxIcon size={20} />
          </div>
          <p className="text-sm leading-relaxed text-muted">
            We sent a confirmation link to <span className="font-semibold break-all text-fg">{sent.email}</span>. Open
            it to activate your account. The link expires in 24 hours.
          </p>
        </div>
        <div className="mt-6 rounded-xl bg-subtle p-4">
          <p className="mb-3 text-xs leading-relaxed text-muted">
            Nothing yet? It can take a minute; check your spam folder too.
          </p>
          <ResendVerification email={sent.email} sentAlready />
        </div>
        <p className="mt-6 text-center text-sm text-muted">
          Confirmed already? <TextLink href="/login">Log in</TextLink>
        </p>
      </AuthCard>
    );
  }

  return (
    <AuthCard title="Create an account" description="Buy services safely, or sell your own.">
      <form onSubmit={onSubmit}>
        <FormError message={error} />
        <Field
          label="Name"
          name="name"
          autoComplete="name"
          minLength={2}
          maxLength={100}
          required
          error={fieldErrors.name}
        />
        <Field label="Email" name="email" type="email" autoComplete="email" required error={fieldErrors.email} />
        <Field
          label="WhatsApp number (optional)"
          hint={whatsAppOn ? "For example 0812 3456 7890. Lets you verify by WhatsApp." : "For example 0812 3456 7890."}
          name="phone"
          type="tel"
          inputMode="tel"
          autoComplete="tel"
          maxLength={30}
          value={phone}
          onChange={(e) => setPhone(e.target.value)}
          error={fieldErrors.phone}
        />
        <Field
          label="Password"
          hint="At least 8 characters."
          name="password"
          type="password"
          autoComplete="new-password"
          minLength={8}
          maxLength={72}
          required
          error={fieldErrors.password}
        />
        <Choices
          legend="I want to"
          name="role"
          options={[
            { value: "buyer", title: "Buy services", text: "Hire and pay safely" },
            { value: "seller", title: "Sell services", text: "Offer work, get paid" },
          ]}
        />
        {canChoose && (
          <Choices
            legend="Verify my account by"
            name="verify_via"
            options={[
              { value: "email", title: "Email", text: "We email you a link", icon: <InboxIcon size={16} /> },
              { value: "whatsapp", title: "WhatsApp", text: "We send you a code", icon: <ChatIcon size={16} /> },
            ]}
            error={fieldErrors.verify_via}
          />
        )}
        <SubmitButton pending={pending}>Register</SubmitButton>
      </form>
      <p className="mt-6 text-center text-sm text-muted">
        Already have an account? <TextLink href="/login">Log in</TextLink>
      </p>
    </AuthCard>
  );
}

function Choices({
  legend,
  name,
  options,
  error,
}: {
  legend: string;
  name: string;
  options: { value: string; title: string; text: string; icon?: ReactNode }[];
  error?: string;
}) {
  return (
    <fieldset className="mb-6">
      <legend className="mb-1.5 text-sm font-medium">{legend}</legend>
      <div className="grid grid-cols-2 gap-3">
        {options.map((o, i) => (
          <label
            key={o.value}
            className="cursor-pointer rounded-xl border border-line-strong p-3 transition-colors has-checked:border-brand has-checked:bg-brand-soft has-focus-visible:ring-4 has-focus-visible:ring-ring"
          >
            <input type="radio" name={name} value={o.value} defaultChecked={i === 0} className="sr-only" />
            <span className="flex items-center gap-1.5 text-sm font-semibold">
              {o.icon}
              {o.title}
            </span>
            <span className="block text-xs text-muted">{o.text}</span>
          </label>
        ))}
      </div>
      {error && <p className="mt-1.5 text-xs font-medium text-red-600 dark:text-red-400">{error}</p>}
    </fieldset>
  );
}
