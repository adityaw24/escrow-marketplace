import type { NextConfig } from "next";

// The browser calls the Go API directly on its own origin (NEXT_PUBLIC_API_URL,
// for example https://api.yourdomain.com); the API allows this site via CORS.

const nextConfig: NextConfig = {
  cacheComponents: true,
  partialPrefetching: true,
  turbopack: {
    rules: {
      "*.css": {
        loaders: ["@tailwindcss/turbopack"],
        as: "*.css",
      },
    },
  },
};

export default nextConfig;
