import type { Order, OrderStatus } from "./api";

/** The happy path an order moves along; cancelled sits outside it. */
export const ORDER_STEPS: { status: OrderStatus; label: string }[] = [
  { status: "pending_payment", label: "Ordered" },
  { status: "paid", label: "Paid" },
  { status: "in_progress", label: "In progress" },
  { status: "delivered", label: "Delivered" },
  { status: "completed", label: "Completed" },
];

/** Statuses where the order waits on this side of the deal. */
const WAITING_ON: Record<Order["my_role"], OrderStatus[]> = {
  buyer: ["pending_payment", "delivered"],
  seller: ["paid", "in_progress"],
};

/** Paid and not finished yet: the money sits in escrow. */
export const OPEN_STATUSES: OrderStatus[] = ["paid", "in_progress", "delivered"];

export const needsMyAction = (o: Order) => WAITING_ON[o.my_role].includes(o.status);

/** 0 to 1 along ORDER_STEPS; cancelled counts as 0. */
export function orderProgress(status: OrderStatus): number {
  const i = ORDER_STEPS.findIndex((s) => s.status === status);
  return i < 0 ? 0 : i / (ORDER_STEPS.length - 1);
}

/** One short line saying what happens next, from this user's side. */
export function nextStep(o: Order): string {
  const buyer = o.my_role === "buyer";
  switch (o.status) {
    case "pending_payment":
      return buyer ? "Pay to put the money in escrow and start the order" : "Waiting for the buyer to pay";
    case "paid":
      return buyer ? "Paid into escrow. Waiting for the seller to start" : "Payment is in escrow. Start the work";
    case "in_progress":
      return buyer ? "The seller is working on it" : "Deliver the work when it is ready";
    case "delivered":
      return buyer ? "Review the delivery, then accept or ask for a revision" : "Waiting for the buyer to review";
    case "completed":
      return buyer ? "Done. The seller has been paid" : "Done. The money is in your wallet";
    case "cancelled":
      return "Cancelled";
  }
}
