import { LockIcon } from "./icons";

export function SiteFooter() {
  return (
    <footer className="border-t border-line">
      <div className="mx-auto flex w-full max-w-6xl flex-wrap items-center justify-between gap-2 px-4 py-6 text-xs text-muted sm:px-6">
        <p className="flex items-center gap-1.5">
          <LockIcon size={13} />
          Payments are held in escrow and processed by Xendit (test mode: no real money moves).
        </p>
        <p>Escrow Marketplace · portfolio project</p>
      </div>
    </footer>
  );
}
