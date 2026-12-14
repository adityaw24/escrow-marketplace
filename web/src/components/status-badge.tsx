import type { OrderStatus } from "@/lib/api";
import { ORDER_STATUS } from "@/lib/format";

import { Badge } from "./ui";

export function StatusBadge({ status }: { status: OrderStatus }) {
  const s = ORDER_STATUS[status];
  return (
    <Badge tone={s.tone} dot>
      {s.label}
    </Badge>
  );
}
