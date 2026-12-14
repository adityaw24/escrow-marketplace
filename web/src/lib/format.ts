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


export const ORDER_STATUS: Record<OrderStatus, { label: string; className: string }> = {
  pending_payment: { label: "Waiting for payment", className: "bg-amber-100 text-amber-800 dark:bg-amber-950 dark:text-amber-300" },
  paid: { label: "Paid, waiting for seller", className: "bg-sky-100 text-sky-800 dark:bg-sky-950 dark:text-sky-300" },
  in_progress: { label: "In progress", className: "bg-indigo-100 text-indigo-800 dark:bg-indigo-950 dark:text-indigo-300" },
  delivered: { label: "Delivered, awaiting review", className: "bg-violet-100 text-violet-800 dark:bg-violet-950 dark:text-violet-300" },
  completed: { label: "Completed", className: "bg-emerald-100 text-emerald-800 dark:bg-emerald-950 dark:text-emerald-300" },
  cancelled: { label: "Cancelled", className: "bg-zinc-200 text-zinc-700 dark:bg-zinc-800 dark:text-zinc-300" },
};

export const ORDER_ACTION: Record<OrderAction, { label: string; needsNote?: string; confirm?: string; danger?: boolean }> = {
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
