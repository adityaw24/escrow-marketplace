import Link from "next/link";

export default function Home() {
  return (
    <main className="mx-auto flex w-full max-w-3xl flex-1 flex-col justify-center px-4 py-24">
      <h1 className="mb-4 text-4xl font-semibold tracking-tight">Escrow Marketplace</h1>
      <p className="mb-8 max-w-xl text-lg opacity-70">
        Hire freelancers safely. Your payment is held in escrow and released to the seller only when the work is done.
      </p>
      <div className="flex gap-3">
        <Link href="/register" className="rounded-md bg-emerald-600 px-5 py-2.5 font-medium text-white hover:bg-emerald-700">
          Get started
        </Link>
        <Link href="/listings" className="rounded-md border border-black/15 px-5 py-2.5 font-medium dark:border-white/20">
          Browse services
        </Link>
      </div>
    </main>
  );
}
