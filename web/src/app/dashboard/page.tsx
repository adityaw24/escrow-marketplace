"use client";

import {
  ArrowRight,
  BadgeCheck,
  Briefcase,
  CalendarDays,
  ChevronRight,
  CircleCheck,
  Clock,
  Inbox,
  LayoutDashboard,
  Lock,
  LogOut,
  type LucideIcon,
  Mail,
  Phone,
  Search,
  ShoppingCart,
  Store,
  Wallet,
  Zap,
} from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";

import { StatusBadge } from "@/components/status-badge";
import { Badge, Button, buttonClass, cn, Page, PageMessage, type Tone } from "@/components/ui";
import { ApiError, authApi, ordersApi, walletApi, type Order, type User } from "@/lib/api";
import { formatDateTime, formatRupiah } from "@/lib/format";
import { needsMyAction, OPEN_STATUSES } from "@/lib/order-flow";

const ROLE_LABEL: Record<User["role"], string> = { buyer: "Buyer", seller: "Seller", admin: "Admin" };

const OPEN = OPEN_STATUSES;
const needsMe = needsMyAction;

const TILE: Record<Tone, string> = {
  neutral: "bg-slate-100 text-slate-600 dark:bg-slate-800 dark:text-slate-300",
  brand: "bg-brand-soft text-brand-text",
  success: "bg-emerald-50 text-emerald-600 dark:bg-emerald-950/60 dark:text-emerald-300",
  warning: "bg-amber-50 text-amber-600 dark:bg-amber-950/60 dark:text-amber-300",
  danger: "bg-red-50 text-red-600 dark:bg-red-950/60 dark:text-red-300",
  info: "bg-sky-50 text-sky-600 dark:bg-sky-950/60 dark:text-sky-300",
  accent: "bg-violet-50 text-violet-600 dark:bg-violet-950/60 dark:text-violet-300",
};

function greeting(): string {
  const h = new Date().getHours();
  if (h >= 4 && h < 11) return "Good morning";
  if (h >= 11 && h < 18) return "Good afternoon";
  return "Good evening";
}

export default function DashboardPage() {
  const router = useRouter();
  const [user, setUser] = useState<User | null>(null);
  const [orders, setOrders] = useState<Order[] | null>(null);
  const [available, setAvailable] = useState<number | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [leaving, setLeaving] = useState(false);

  useEffect(() => {
    authApi
      .me()
      .then(({ user }) => {
        setUser(user);
        ordersApi
          .mine()
          .then(({ items }) => setOrders(items))
          .catch(() => setOrders([]));
        if (user.role === "seller")
          walletApi
            .get()
            .then(({ wallet }) => setAvailable(wallet.available))
            .catch(() => setAvailable(null));
      })
      .catch((err) => {
        if (err instanceof ApiError && err.status === 401) router.replace("/login");
        else setError("Could not load your account. Please try again in a moment.");
      });
  }, [router]);

  async function logout() {
    setLeaving(true);
    try {
      await authApi.logout();
    } finally {
      router.replace("/login");
    }
  }

  if (error) return <PageMessage title="Something went wrong">{error}</PageMessage>;
  if (!user) return <DashboardSkeleton />;

  const firstName = user.name.split(" ")[0];
  const memberSince = new Date(user.created_at).toLocaleDateString("en-GB", { month: "long", year: "numeric" });

  return (
    <Page width="xl">
      {/* Hero */}
      <header className="relative mb-8 overflow-hidden rounded-3xl border border-line bg-surface px-6 py-8 sm:px-10 sm:py-10">
        <div aria-hidden className="bg-glow absolute inset-0" />
        <div aria-hidden className="bg-grid absolute inset-0" />
        <div className="relative flex flex-wrap items-center gap-6">
          <span className="grid size-16 shrink-0 place-items-center rounded-2xl bg-gradient-to-br from-indigo-500 via-violet-500 to-fuchsia-500 text-2xl font-extrabold text-white shadow-lg shadow-indigo-500/30 sm:size-20 sm:text-3xl">
            {user.name.slice(0, 1).toUpperCase()}
          </span>
          <div className="min-w-0 flex-1">
            <p className="text-sm font-medium text-muted">{greeting()},</p>
            <h1 className="truncate text-3xl font-extrabold tracking-tight sm:text-4xl">{firstName}</h1>
            <div className="mt-3 flex flex-wrap items-center gap-2">
              <Badge tone={user.role === "admin" ? "accent" : "brand"}>{ROLE_LABEL[user.role]}</Badge>
              <span className="inline-flex items-center gap-1.5 text-xs text-muted">
                <CalendarDays size={13} />
                Member since {memberSince}
              </span>
              {user.email_verified && (
                <span className="inline-flex items-center gap-1 text-xs font-medium text-emerald-600 dark:text-emerald-400">
                  <BadgeCheck size={14} />
                  Verified
                </span>
              )}
            </div>
          </div>
          <div className="w-full sm:w-auto">
            <Button variant="secondary" block onClick={logout} loading={leaving}>
              <LogOut size={15} />
              Log out
            </Button>
          </div>
        </div>
      </header>

      <div className="grid gap-6 lg:grid-cols-3">
        <div className="min-w-0 space-y-6 lg:col-span-2">
          <Stats user={user} orders={orders} available={available} />
          <RecentOrders orders={orders} role={user.role} />
        </div>

        <aside className="space-y-6">
          <QuickActions role={user.role} />
          <AccountCard user={user} memberSince={memberSince} />
        </aside>
      </div>
    </Page>
  );
}

/* Stats ------------------------------------------------------------------------ */

function Stats({ user, orders, available }: { user: User; orders: Order[] | null; available: number | null }) {
  if (!orders)
    return (
      <div className="grid grid-cols-3 gap-3 sm:gap-4 xl:grid-cols-4">
        {[0, 1, 2, 3].map((i) => (
          <div key={i} className="h-32 animate-pulse rounded-3xl bg-subtle last:col-span-3 xl:last:col-span-1" />
        ))}
      </div>
    );

  const waiting = orders.filter(needsMe).length;
  const open = orders.filter((o) => OPEN.includes(o.status)).length;
  const done = orders.filter((o) => o.status === "completed").length;
  const inEscrow = orders
    .filter((o) => o.my_role === "buyer" && OPEN.includes(o.status))
    .reduce((s, o) => s + o.amount, 0);

  const money =
    user.role === "seller" && available !== null
      ? { label: "Available to withdraw", value: formatRupiah(available), icon: Wallet }
      : { label: "Your money in escrow", value: formatRupiah(inEscrow), icon: Lock };

  const items: { label: string; value: string | number; icon: LucideIcon; tone: Tone }[] = [
    { label: "Needs your action", value: waiting, icon: Zap, tone: waiting ? "warning" : "neutral" },
    { label: "In progress", value: open, icon: Clock, tone: "info" },
    { label: "Completed", value: done, icon: CircleCheck, tone: "success" },
  ];

  return (
    <div className="grid grid-cols-3 gap-3 sm:gap-4 xl:grid-cols-4">
      {items.map((s) => (
        <div key={s.label} className="rounded-3xl border border-line bg-surface p-4 shadow-sm sm:p-5">
          <span className={cn("grid size-9 place-items-center rounded-xl sm:size-10", TILE[s.tone])}>
            <s.icon size={18} />
          </span>
          <p className="mt-3 text-2xl font-extrabold tracking-tight tabular-nums sm:mt-4 sm:text-3xl">{s.value}</p>
          <p className="text-xs leading-snug text-muted sm:text-sm">{s.label}</p>
        </div>
      ))}
      <div className="relative col-span-3 overflow-hidden rounded-3xl bg-gradient-to-br from-indigo-600 via-violet-600 to-fuchsia-600 p-5 text-white shadow-lg shadow-indigo-500/20 xl:col-span-1">
        <div aria-hidden className="bg-stripes absolute inset-0 opacity-30" />
        <div className="relative">
          <span className="grid size-10 place-items-center rounded-xl bg-white/15 ring-1 ring-white/25">
            <money.icon size={19} />
          </span>
          <p className="mt-4 truncate text-2xl font-extrabold tracking-tight tabular-nums">{money.value}</p>
          <p className="text-sm text-white/80">{money.label}</p>
        </div>
      </div>
    </div>
  );
}

/* Recent orders ------------------------------------------------------------------ */

function RecentOrders({ orders, role }: { orders: Order[] | null; role: User["role"] }) {
  const recent = orders
    ? [...orders].sort((a, b) => b.updated_at.localeCompare(a.updated_at)).slice(0, 5)
    : null;

  return (
    <section className="rounded-3xl border border-line bg-surface shadow-sm">
      <div className="flex items-center justify-between gap-3 px-5 pt-5 pb-3 sm:px-6">
        <h2 className="text-lg font-bold tracking-tight">Recent orders</h2>
        {orders && orders.length > 0 && (
          <Link href="/orders" className="inline-flex items-center gap-1 text-sm font-semibold text-brand-text hover:underline">
            View all
            <ArrowRight size={14} />
          </Link>
        )}
      </div>

      {!recent ? (
        <div className="space-y-2 px-5 pb-5 sm:px-6">
          {[0, 1, 2].map((i) => (
            <div key={i} className="h-16 animate-pulse rounded-2xl bg-subtle" />
          ))}
        </div>
      ) : recent.length === 0 ? (
        <div className="flex flex-col items-center px-6 pt-6 pb-10 text-center">
          <span className="grid size-14 place-items-center rounded-2xl bg-brand-soft text-brand-text">
            <Inbox size={26} />
          </span>
          <p className="mt-4 font-semibold">No orders yet</p>
          <p className="mt-1 max-w-sm text-sm text-muted">
            {role === "seller"
              ? "When someone orders one of your services, it shows up here."
              : "Order a service and your payment stays in escrow until you accept the work."}
          </p>
          <Link
            href={role === "seller" ? "/dashboard/listings" : "/listings"}
            className={buttonClass({ size: "sm", className: "mt-5" })}
          >
            {role === "seller" ? "Manage my services" : "Browse services"}
          </Link>
        </div>
      ) : (
        <ul className="px-2 pb-2 sm:px-3 sm:pb-3">
          {recent.map((o) => {
            const buying = o.my_role === "buyer";
            const Icon = buying ? ShoppingCart : Store;
            return (
              <li key={o.id}>
                <Link
                  href={`/orders/${o.id}`}
                  className="group flex items-center gap-4 rounded-2xl px-3 py-3 transition-colors hover:bg-subtle"
                >
                  <span className={cn("grid size-10 shrink-0 place-items-center rounded-xl", TILE[buying ? "info" : "accent"])}>
                    <Icon size={18} />
                  </span>
                  <span className="min-w-0 flex-1">
                    <span className="flex items-center gap-2">
                      <span className="truncate font-semibold">{o.title}</span>
                      {needsMe(o) && (
                        <span className="shrink-0 rounded-full bg-amber-500 px-2 py-0.5 text-[10px] font-bold tracking-wide text-white uppercase">
                          Your turn
                        </span>
                      )}
                    </span>
                    <span className="block truncate text-xs text-muted">
                      {buying ? "You're buying" : "You're selling"} · {formatDateTime(o.updated_at)}
                    </span>
                  </span>
                  <span className="hidden shrink-0 text-right sm:block">
                    <span className="block font-bold tabular-nums">{formatRupiah(o.amount)}</span>
                    <span className="mt-1 block">
                      <StatusBadge status={o.status} />
                    </span>
                  </span>
                  <ChevronRight size={16} className="shrink-0 text-faint transition-transform group-hover:translate-x-0.5" />
                </Link>
              </li>
            );
          })}
        </ul>
      )}
    </section>
  );
}

/* Sidebar ------------------------------------------------------------------------ */

function QuickActions({ role }: { role: User["role"] }) {
  const actions: { href: string; icon: LucideIcon; title: string; text: string; gradient: string }[] = [
    ...(role === "admin"
      ? [
          {
            href: "/admin",
            icon: LayoutDashboard,
            title: "Admin console",
            text: "Balances, payments, payouts, webhooks",
            gradient: "from-indigo-500 to-violet-500",
          },
        ]
      : []),
    ...(role === "seller"
      ? [
          {
            href: "/dashboard/listings",
            icon: Briefcase,
            title: "My services",
            text: "Publish, edit or pause your offers",
            gradient: "from-amber-500 to-orange-500",
          },
          {
            href: "/dashboard/wallet",
            icon: Wallet,
            title: "Wallet and payouts",
            text: "Withdraw to your bank",
            gradient: "from-emerald-500 to-teal-500",
          },
        ]
      : [
          {
            href: "/listings",
            icon: Search,
            title: "Browse services",
            text: "Hire with escrow protection",
            gradient: "from-sky-500 to-indigo-500",
          },
        ]),
    {
      href: "/orders",
      icon: Inbox,
      title: "My orders",
      text: "Progress, chat and deliveries",
      gradient: "from-violet-500 to-fuchsia-500",
    },
  ];

  return (
    <section className="rounded-3xl border border-line bg-surface p-5 shadow-sm">
      <h2 className="mb-3 text-lg font-bold tracking-tight">Quick actions</h2>
      <ul className="space-y-2">
        {actions.map((a) => (
          <li key={a.href}>
            <Link
              href={a.href}
              className="group flex items-center gap-3 rounded-2xl border border-line p-3 transition hover:-translate-y-0.5 hover:border-brand/40 hover:shadow-md"
            >
              <span
                className={cn(
                  "grid size-10 shrink-0 place-items-center rounded-xl bg-gradient-to-br text-white shadow-sm",
                  a.gradient,
                )}
              >
                <a.icon size={18} />
              </span>
              <span className="min-w-0 flex-1">
                <span className="block text-sm font-semibold">{a.title}</span>
                <span className="block truncate text-xs text-muted">{a.text}</span>
              </span>
              <ArrowRight size={15} className="text-faint transition-transform group-hover:translate-x-0.5 group-hover:text-brand-text" />
            </Link>
          </li>
        ))}
      </ul>
    </section>
  );
}

function AccountCard({ user, memberSince }: { user: User; memberSince: string }) {
  const rows: { icon: LucideIcon; label: string; value: string; verified?: boolean }[] = [
    { icon: Mail, label: "Email", value: user.email, verified: user.email_verified },
    ...(user.phone ? [{ icon: Phone, label: "WhatsApp", value: user.phone, verified: user.phone_verified }] : []),
    { icon: CalendarDays, label: "Member since", value: memberSince },
  ];
  return (
    <section className="rounded-3xl border border-line bg-surface p-5 shadow-sm">
      <h2 className="mb-3 text-lg font-bold tracking-tight">Account</h2>
      <ul className="divide-y divide-line">
        {rows.map((r) => (
          <li key={r.label} className="flex items-center gap-3 py-3 first:pt-0 last:pb-0">
            <span className={cn("grid size-9 shrink-0 place-items-center rounded-lg", TILE.neutral)}>
              <r.icon size={16} />
            </span>
            <span className="min-w-0 flex-1">
              <span className="block text-xs text-muted">{r.label}</span>
              <span className="block truncate text-sm font-medium">{r.value}</span>
            </span>
            {r.verified !== undefined &&
              (r.verified ? (
                <BadgeCheck size={17} className="shrink-0 text-emerald-500" aria-label="Verified" />
              ) : (
                <Badge tone="warning">Unverified</Badge>
              ))}
          </li>
        ))}
      </ul>
    </section>
  );
}

function DashboardSkeleton() {
  return (
    <Page width="xl">
      <div className="mb-8 h-44 animate-pulse rounded-3xl bg-subtle" />
      <div className="grid gap-6 lg:grid-cols-3">
        <div className="space-y-6 lg:col-span-2">
          <div className="grid grid-cols-2 gap-4 xl:grid-cols-4">
            {[0, 1, 2, 3].map((i) => (
              <div key={i} className="h-32 animate-pulse rounded-3xl bg-subtle" />
            ))}
          </div>
          <div className="h-72 animate-pulse rounded-3xl bg-subtle" />
        </div>
        <div className="space-y-6">
          <div className="h-56 animate-pulse rounded-3xl bg-subtle" />
          <div className="h-44 animate-pulse rounded-3xl bg-subtle" />
        </div>
      </div>
    </Page>
  );
}
