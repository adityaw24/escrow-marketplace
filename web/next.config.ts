import path from "node:path";
import type { NextConfig } from "next";

// In production vercel.json passes /api on to the Go API; in development the browser
// calls it on its own origin (NEXT_PUBLIC_API_URL), which allows this site via CORS.

const nextConfig: NextConfig = {
  cacheComponents: true,
  partialPrefetching: true,
  // The old production address moves to the custom domain. Preview URLs are untouched.
  async redirects() {
    return [
      {
        source: "/:path*",
        has: [{ type: "host", value: "escrow-marketplace-pi.vercel.app" }],
        destination: "https://escrow.wisnuaditya.id/:path*",
        permanent: true,
      },
    ];
  },
  turbopack: {
    // The repo root has its own package-lock.json (Neon's neon.ts tooling), so pin the
    // root to this app instead of letting Next.js guess.
    root: path.join(__dirname),
    rules: {
      "*.css": {
        loaders: ["@tailwindcss/turbopack"],
        as: "*.css",
      },
    },
  },
};

export default nextConfig;
