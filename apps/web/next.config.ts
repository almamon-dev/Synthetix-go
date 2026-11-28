import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  output: "standalone",
  transpilePackages: ["@erp/api-contract", "@erp/ui"],
};

export default nextConfig;

