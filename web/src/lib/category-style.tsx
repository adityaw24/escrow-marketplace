import type { ReactNode } from "react";

import { BriefcaseIcon, CodeIcon, DocIcon, MegaphoneIcon, PenIcon, VideoIcon } from "@/components/icons";

/** Cover gradient and icon per listing category, so cards are recognisable at a glance. */
export const CATEGORY_STYLE: Record<string, { gradient: string; icon: (size: number) => ReactNode }> = {
  design: { gradient: "from-pink-500 via-rose-500 to-orange-400", icon: (s) => <PenIcon size={s} /> },
  development: { gradient: "from-sky-500 via-blue-500 to-indigo-500", icon: (s) => <CodeIcon size={s} /> },
  writing: { gradient: "from-amber-400 via-orange-400 to-rose-400", icon: (s) => <DocIcon size={s} /> },
  marketing: { gradient: "from-emerald-500 via-teal-500 to-cyan-500", icon: (s) => <MegaphoneIcon size={s} /> },
  video: { gradient: "from-violet-500 via-purple-500 to-fuchsia-500", icon: (s) => <VideoIcon size={s} /> },
  other: { gradient: "from-slate-500 via-slate-600 to-slate-700", icon: (s) => <BriefcaseIcon size={s} /> },
};

export function categoryStyle(category: string) {
  return CATEGORY_STYLE[category] ?? CATEGORY_STYLE.other;
}
