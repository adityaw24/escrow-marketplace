import type { Tone } from "@/components/ui";

import type { Category, OrderAction, OrderStatus } from "./api";

const rupiah = new Intl.NumberFormat("id-ID", { style: "currency", currency: "IDR", maximumFractionDigits: 0 });

export function formatRupiah(amount: number): string {
  return rupiah.format(amount);
}

export const CATEGORIES: { value: Category; label: string }[] = [
  { value: "design", label: "Design" },
  { value: "development", label: "Development" },
  { value: "writing", label: "Writing" },
  { value: "marketing", label: "Marketing" },
  { value: "video", label: "Video" },
  { value: "other", label: "Other" },
];

export function categoryLabel(value: string): string {
  return CATEGORIES.find((c) => c.value === value)?.label ?? value;
}

export const ORDER_STATUS: Record<OrderStatus, { label: string; tone: Tone }> = {
  pending_payment: { label: "Waiting for payment", tone: "warning" },
  paid: { label: "Paid, waiting for seller", tone: "info" },
  in_progress: { label: "In progress", tone: "info" },
  delivered: { label: "Delivered, awaiting review", tone: "accent" },
  completed: { label: "Completed", tone: "success" },
  cancelled: { label: "Cancelled", tone: "neutral" },
};

export const ORDER_ACTION: Record<
  OrderAction,
  { label: string; needsNote?: string; confirm?: string; danger?: boolean }
> = {
  pay: { label: "Pay now (simulated)" },
  start: { label: "Start work" },
  deliver: { label: "Deliver work", needsNote: "Describe what you delivered and where to find it" },
  accept: { label: "Accept and complete", confirm: "Accept the delivery? This completes the order." },
  request_revision: { label: "Request revision", needsNote: "What should the seller change?" },
  cancel: { label: "Cancel order", confirm: "Cancel this order?", danger: true },
};

export const EVENT_LABEL: Record<string, string> = {
  create: "placed the order",
  pay: "confirmed the payment",
  cancel: "cancelled the order",
  expire: "cancelled the unpaid order",
  start: "started work",
  deliver: "delivered the work",
  request_revision: "requested a revision",
  accept: "accepted the delivery",
  auto_accept: "completed the order automatically",
};

const dateTime = new Intl.DateTimeFormat("id-ID", { dateStyle: "medium", timeStyle: "short" });

export function formatDateTime(iso: string): string {
  return dateTime.format(new Date(iso));
}

/** "+6281234567890" as "+62 812-3456-7890"; other numbers stay as they are. */
export function formatPhone(e164: string): string {
  const m = /^\+62(\d{3})(\d{3,4})(\d{3,4})$/.exec(e164);
  return m ? `+62 ${m[1]}-${m[2]}-${m[3]}` : e164;
}

const ACRONYMS = new Set(["qr", "qris", "va", "bca", "bni", "bri", "bsi", "bjb", "cimb", "ovo", "dana", "id"]);

/** Xendit method codes such as "BANK_TRANSFER SAHABAT_SAMPOERNA", as "Bank transfer · Sahabat Sampoerna". */
export function formatPaymentMethod(method: string): string {
  const words = (w: string) =>
    w
      .toLowerCase()
      .split("_")
      .filter(Boolean)
      .map((x) => (x === "ewallet" ? "E-wallet" : ACRONYMS.has(x) ? x.toUpperCase() : x[0].toUpperCase() + x.slice(1)))
      .join(" ");
  return method.trim().split(/\s+/).map(words).join(" · ");
}
