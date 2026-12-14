import type { NextConfig } from "next";

// The browser reaches both this app and the API through the gateway
// (http://localhost:8000), which routes /api/* to the Go API.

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
