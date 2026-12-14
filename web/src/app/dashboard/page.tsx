"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState, type ReactNode } from "react";

import { ArrowRightIcon, BriefcaseIcon, InboxIcon, SearchIcon, SettingsIcon, WalletIcon } from "@/components/icons";
import { Badge, Button, Card, DetailList, Loading, Page, PageHeader, PageMessage } from "@/components/ui";
import { ApiError, authApi, type User } from "@/lib/api";

const ROLE_LABEL: Record<User["role"], string> = { buyer: "Buyer", seller: "Seller", admin: "Admin" };

export default function DashboardPage() {
  const router = useRouter();
  const [user, setUser] = useState<User | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [leaving, setLeaving] = useState(false);

  useEffect(() => {
    authApi
      .me()
      .then(({ user }) => setUser(user))
      .catch((err) => {
        if (err instanceof ApiError && err.status === 401) router.replace("/login");
        else setError("Could not load your account. Please try again in a moment.");
      });
  }, [router]);

  async function logout() {
    setLeaving(true);
    await authApi.logout();
    router.replace("/login");
  }

  if (error) return <PageMessage title="Something went wrong">{error}</PageMessage>;
  if (!user)
    return (
      <Page width="md">
        <Loading />
      </Page>
    );

  const shortcuts: { href: string; icon: ReactNode; title: string; text: string }[] = [
    ...(user.role === "seller"
      ? [
          {
            href: "/dashboard/listings",
            icon: <BriefcaseIcon size={20} />,
            title: "My services",
            text: "Publish, edit or pause what you offer.",
          },
          {
            href: "/dashboard/wallet",
            icon: <WalletIcon size={20} />,
            title: "Wallet and payouts",
            text: "See your balance and withdraw to your bank.",
          },
        ]
      : []),
    ...(user.role === "admin"
      ? [
          {
            href: "/admin",
            icon: <SettingsIcon size={20} />,
            title: "Admin dashboard",
            text: "Balances, orders, payments, payouts and webhooks.",
          },
        ]
      : []),
    ...(user.role !== "seller"
      ? [
          {
            href: "/listings",
            icon: <SearchIcon size={20} />,
            title: "Browse services",
            text: "Find a freelancer and pay safely through escrow.",
          },
        ]
      : []),
    {
      href: "/orders",
      icon: <InboxIcon size={20} />,
      title: "My orders",
      text: "Follow progress, chat and accept deliveries.",
    },
  ];

  return (
    <Page width="md">
      <PageHeader
        title={`Hi, ${user.name}`}
        description="Here is what you can do next."
        actions={
          <Button variant="secondary" onClick={logout} loading={leaving}>
            Log out
          </Button>
        }
      />

      <div className="grid gap-4 sm:grid-cols-2">
        {shortcuts.map((s) => (
          <Link
            key={s.href}
            href={s.href}
            className="group flex gap-4 rounded-2xl border border-line bg-surface p-5 shadow-sm transition hover:-translate-y-0.5 hover:border-brand/40 hover:shadow-md"
          >
            <span className="grid size-11 shrink-0 place-items-center rounded-xl bg-brand-soft text-brand-text">
              {s.icon}
            </span>
            <span className="min-w-0 flex-1">
              <span className="flex items-center gap-1 font-semibold">
                {s.title}
                <ArrowRightIcon size={14} className="text-faint transition-transform group-hover:translate-x-0.5" />
              </span>
              <span className="mt-0.5 block text-sm text-muted">{s.text}</span>
            </span>
          </Link>
        ))}
      </div>

      <Card as="section" className="mt-8 p-5 sm:p-6">
        <h2 className="mb-4 font-semibold">Account</h2>
        <DetailList
          items={[
            { label: "Email", value: user.email },
            {
              label: "Role",
              value: <Badge tone={user.role === "admin" ? "accent" : "brand"}>{ROLE_LABEL[user.role]}</Badge>,
            },
            {
              label: "Member since",
              value: new Date(user.created_at).toLocaleDateString("id-ID", { dateStyle: "long" }),
            },
          ]}
        />
      </Card>
    </Page>
  );
}
