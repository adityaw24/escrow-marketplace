import { setSession } from "./session";

export type User = {
  id: string;
  email: string;
  name: string;
  role: "buyer" | "seller" | "admin";
  /** WhatsApp number in E.164 form, if given. */
  phone: string | null;
  email_verified: boolean;
  phone_verified: boolean;
  created_at: string;
};

export type VerifyVia = "email" | "whatsapp";

/** Sent with 403 account_not_verified, once the password was right. */
export type UnverifiedDetails = {
  email: string;
  /** The masked WhatsApp number, if the account has one. */
  whatsapp: string | null;
  whatsapp_enabled: boolean;
};

export type Category = "design" | "development" | "writing" | "marketing" | "video" | "other";
export type ListingStatus = "active" | "paused" | "archived";

export type Listing = {
  id: string;
  seller_id: string;
  seller_name?: string;
  title: string;
  description: string;
  category: Category;
  price: number;
  delivery_days: number;
  status: ListingStatus;
  created_at: string;
  updated_at: string;
};

export type ListingInput = Pick<Listing, "title" | "description" | "category" | "price" | "delivery_days">;

export type Page<T> = { items: T[]; page: number; page_size: number; total: number };

export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
    /** Per-field messages when code is "validation_failed". */
    public fields: Record<string, string> = {},
    /** Extra data some errors carry, such as account_not_verified. */
    public details: Record<string, unknown> | null = null,
  ) {
    super(message);
  }
}

// In production this is the web app's own address, and Vercel passes /api on to the API.
// NEXT_PUBLIC_ values are inlined at build time.
export const API_URL = process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8080";

// apiFetch calls the Go API from the browser. credentials: "include" sends the
// httpOnly session cookie.
export async function apiFetch<T>(path: string, init: RequestInit = {}): Promise<T> {
  const res = await fetch(`${API_URL}/api/v1${path}`, {
    ...init,
    credentials: "include",
    // Content-Type only when there is a body: a plain GET then needs no CORS preflight.
    headers: { ...(init.body ? { "Content-Type": "application/json" } : {}), ...init.headers },
  });

  if (res.status === 204) return undefined as T;

  const body = await res.json().catch(() => null);
  if (!res.ok) {
    throw new ApiError(
      res.status,
      body?.error?.code ?? "unknown_error",
      body?.error?.message ?? `Request failed (${res.status})`,
      body?.error?.fields ?? {},
      body?.error?.details ?? null,
    );
  }
  return body as T;
}

export const authApi = {
  register: (input: {
    email: string;
    name: string;
    password: string;
    role: "buyer" | "seller";
    phone?: string;
    verify_via?: VerifyVia;
  }) =>
    apiFetch<{ user: User; verify_via: VerifyVia }>("/auth/register", { method: "POST", body: JSON.stringify(input) }),
  verificationMethods: () => apiFetch<{ email: boolean; whatsapp: boolean }>("/auth/verification-methods"),
  login: (input: { email: string; password: string }) =>
    signedIn(apiFetch<{ user: User }>("/auth/login", { method: "POST", body: JSON.stringify(input) })),
  logout: () => apiFetch<void>("/auth/logout", { method: "POST" }).finally(() => setSession(null)),
  /** Confirms the address from an emailed link and logs the user in. */
  verifyEmail: (token: string) =>
    signedIn(apiFetch<{ user: User }>("/auth/verify-email", { method: "POST", body: JSON.stringify({ token }) })),
  /** Always accepted, so it reveals nothing about which addresses have accounts. */
  resendVerification: (email: string) =>
    apiFetch<{ message: string }>("/auth/resend-verification", { method: "POST", body: JSON.stringify({ email }) }),
  /** Always accepted when WhatsApp is on; sends only to an unverified account's number. */
  sendWhatsAppCode: (email: string) =>
    apiFetch<{ message: string }>("/auth/whatsapp/send-code", { method: "POST", body: JSON.stringify({ email }) }),
  /** Checks the six-digit WhatsApp code and logs the user in. */
  verifyWhatsApp: (email: string, code: string) =>
    signedIn(apiFetch<{ user: User }>("/auth/whatsapp/verify", { method: "POST", body: JSON.stringify({ email, code }) })),
  /** The signed-in user. Also keeps the header's session hint in step: a 401 marks the browser signed out. */
  me: () =>
    signedIn(apiFetch<{ user: User }>("/me")).catch((err) => {
      if (err instanceof ApiError && err.status === 401) setSession(null);
      throw err;
    }),
};

// signedIn records the user from any response that proves a live session.
function signedIn(request: Promise<{ user: User }>): Promise<{ user: User }> {
  return request.then((res) => {
    setSession(res.user);
    return res;
  });
}

export const listingsApi = {
  mine: () => apiFetch<{ items: Listing[] }>("/me/listings"),
  create: (input: ListingInput) =>
    apiFetch<{ listing: Listing }>("/listings", { method: "POST", body: JSON.stringify(input) }),
  update: (id: string, input: Partial<ListingInput> & { status?: "active" | "paused" }) =>
    apiFetch<{ listing: Listing }>(`/listings/${id}`, { method: "PATCH", body: JSON.stringify(input) }),
  archive: (id: string) => apiFetch<void>(`/listings/${id}`, { method: "DELETE" }),
};

export type OrderStatus = "pending_payment" | "paid" | "in_progress" | "delivered" | "completed" | "cancelled";
export type OrderAction = "pay" | "cancel" | "start" | "deliver" | "request_revision" | "accept";

export type Order = {
  id: string;
  listing_id: string;
  buyer_id: string;
  seller_id: string;
  title: string;
  amount: number;
  /** The platform's cut, fixed when the order was placed. The seller receives amount - platform_fee. */
  platform_fee: number;
  delivery_days: number;
  requirements: string;
  status: OrderStatus;
  my_role: "buyer" | "seller";
  created_at: string;
  updated_at: string;
  paid_at: string | null;
  delivered_at: string | null;
  completed_at: string | null;
  cancelled_at: string | null;
  /** While unpaid: when the order is cancelled automatically. */
  payment_due_at: string | null;
  /** While delivered: when the order completes automatically if the buyer does not answer. */
  auto_completes_at: string | null;
};

export type OrderEvent = {
  action: string;
  actor_name: string;
  from_status: OrderStatus | null;
  to_status: OrderStatus;
  note: string;
  created_at: string;
};

export type OrderDetail = { order: Order; available_actions: OrderAction[]; events: OrderEvent[] };

export const ordersApi = {
  create: (listingId: string, requirements: string) =>
    apiFetch<{ order: Order }>("/orders", {
      method: "POST",
      body: JSON.stringify({ listing_id: listingId, requirements }),
    }),
  mine: () => apiFetch<{ items: Order[] }>("/me/orders"),
  get: (id: string) => apiFetch<OrderDetail>(`/orders/${id}`),
  act: (id: string, action: OrderAction, note = "") =>
    apiFetch<{ order: Order; available_actions: OrderAction[] }>(`/orders/${id}/actions`, {
      method: "POST",
      body: JSON.stringify({ action, note }),
    }),
};

export type PaymentStatus = "pending" | "paid" | "expired" | "failed" | "refund_required";

export type Payment = {
  id: string;
  status: PaymentStatus;
  amount: number;
  checkout_url: string | null;
  payment_method: string | null;
  expires_at: string | null;
  paid_at: string | null;
  created_at: string;
};

export const paymentsApi = {
  /** Resolves to null when there is no payment yet. Rejects with 404 if online payments are off. */
  get: (orderId: string) => apiFetch<{ payment: Payment | null }>(`/orders/${orderId}/payment`),
  checkout: (orderId: string) => apiFetch<{ payment: Payment }>(`/orders/${orderId}/payment`, { method: "POST" }),
  /** Like get, but an open payment is first checked with Xendit (at most every few seconds). */
  refresh: (orderId: string) =>
    apiFetch<{ payment: Payment | null }>(`/orders/${orderId}/payment/refresh`, { method: "POST" }),
};

export type ChatMessage = {
  id: number;
  order_id: string;
  sender_id: string;
  sender_name: string;
  body: string;
  created_at: string;
};

export const chatApi = {
  list: (orderId: string, after = 0) =>
    apiFetch<{ items: ChatMessage[] }>(`/orders/${orderId}/messages?after=${after}`),
  send: (orderId: string, body: string) =>
    apiFetch<{ id: number }>(`/orders/${orderId}/messages`, { method: "POST", body: JSON.stringify({ body }) }),
  /**
   * WebSocket URL for the live stream. Vercel does not pass sockets on, so they go to the
   * API's own domain (NEXT_PUBLIC_WS_ORIGIN), where a ticket stands in for the session cookie.
   */
  streamUrl: async (orderId: string, after: number) => {
    const { ticket } = await apiFetch<{ ticket: string }>(`/orders/${orderId}/messages/ticket`, { method: "POST" });
    const origin = (process.env.NEXT_PUBLIC_WS_ORIGIN || API_URL).replace(/^http/, "ws");
    return `${origin}/api/v1/orders/${orderId}/messages/ws?after=${after}&ticket=${encodeURIComponent(ticket)}`;
  },
};

export type AdminOverview = {
  gmv: number;
  balanced: boolean;
  users: { key: string; count: number }[];
  orders: { key: OrderStatus; count: number }[];
  accounts: { code: string; kind: string; balance: number }[];
  attention: { refunds_required: number; payments_failed: number; payouts_failed: number; payouts_stuck: number };
};

export type AdminOrder = {
  id: string;
  title: string;
  amount: number;
  platform_fee: number;
  status: OrderStatus;
  created_at: string;
  updated_at: string;
  buyer_name: string;
  buyer_email: string;
  seller_name: string;
  seller_email: string;
};

export type AdminPayment = {
  id: string;
  order_id: string;
  order_title: string;
  provider: string;
  provider_ref: string | null;
  amount: number;
  status: PaymentStatus;
  payment_method: string | null;
  failure_reason: string | null;
  created_at: string;
  paid_at: string | null;
};

export type AdminPayout = {
  id: string;
  seller_id: string;
  seller_name: string;
  seller_email: string;
  amount: number;
  channel_code: string;
  account_number: string;
  account_holder_name: string;
  provider_ref: string | null;
  status: PayoutStatus;
  failure_code: string | null;
  created_at: string;
  updated_at: string;
};

export type ProviderEvent = {
  kind: "invoice" | "payout";
  reference: string;
  status: string;
  source: "webhook" | "status_check" | "create";
  received_at: string;
  order_id: string | null;
};

export type AdminWebhooks = {
  last_webhook: { invoice: string | null; payout: string | null };
  items: ProviderEvent[];
};

export type AdminOrderDetail = {
  order: Omit<Order, "my_role" | "payment_due_at" | "auto_completes_at">;
  events: (OrderEvent & { actor_id: string | null })[];
  messages: ChatMessage[];
};

const statusQuery = (status: string) => (status ? `?status=${encodeURIComponent(status)}` : "");

export const adminApi = {
  overview: () => apiFetch<AdminOverview>("/admin/overview"),
  orders: (status = "") => apiFetch<{ items: AdminOrder[] }>(`/admin/orders${statusQuery(status)}`),
  order: (id: string) => apiFetch<AdminOrderDetail>(`/admin/orders/${id}`),
  payments: (status = "") => apiFetch<{ items: AdminPayment[] }>(`/admin/payments${statusQuery(status)}`),
  payouts: (status = "") => apiFetch<{ items: AdminPayout[] }>(`/admin/payouts${statusQuery(status)}`),
  webhooks: (source = "") =>
    apiFetch<AdminWebhooks>(`/admin/webhooks${source ? `?source=${encodeURIComponent(source)}` : ""}`),
};

export type Wallet = {
  /** Can be withdrawn now. */
  available: number;
  /** From paid orders the buyer has not accepted yet, after fees. */
  in_escrow: number;
  /** Payouts on their way to the bank. */
  in_transit: number;
  paid_out: number;
};

export type PayoutChannel = { code: string; name: string; category: "BANK" | "EWALLET"; min: number; max: number };

export type PayoutStatus = "pending" | "processing" | "succeeded" | "failed" | "reversed";

export type Payout = {
  id: string;
  amount: number;
  channel_code: string;
  /** Masked: only the last 4 digits. */
  account_number: string;
  account_holder_name: string;
  status: PayoutStatus;
  failure_code: string | null;
  estimated_arrival_at: string | null;
  created_at: string;
  updated_at: string;
};

export type LedgerEntry = {
  id: number;
  kind: "escrow_released" | "payout_requested" | "payout_failed" | "payout_reversed";
  /** Positive: money in. Negative: money out. */
  amount: number;
  order_id: string | null;
  order_title: string | null;
  payout_id: string | null;
  created_at: string;
};

export type WalletDetail = {
  wallet: Wallet;
  min_payout: number;
  enabled: boolean;
  channels: PayoutChannel[];
  payouts: Payout[];
};

export type PayoutInput = {
  amount: number;
  channel_code: string;
  account_number: string;
  account_holder_name: string;
};

export const walletApi = {
  get: () => apiFetch<WalletDetail>("/wallet"),
  entries: () => apiFetch<{ items: LedgerEntry[] }>("/wallet/entries"),
  withdraw: (input: PayoutInput) =>
    apiFetch<{ payout: Payout }>("/payouts", { method: "POST", body: JSON.stringify(input) }),
};
