import { createMDX } from 'fumadocs-mdx/next';

const withMDX = createMDX();

// GitHub Pages serves the project site under /litara (ADR-0135). DOCS_BASE_PATH="" builds for a host's root.
const basePath = process.env.DOCS_BASE_PATH ?? '/litara';

/** @type {import('next').NextConfig} */
const config = {
  output: 'export',
  basePath,
  // Every page is a folder with index.html, so /guides/library and /guides/library/ both work on Pages.
  trailingSlash: true,
  images: { unoptimized: true },
  env: { NEXT_PUBLIC_BASE_PATH: basePath },
  reactStrictMode: true,
};

export default withMDX(config);
