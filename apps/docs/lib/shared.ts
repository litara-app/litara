export const appName = 'Litara';
export const repoUrl = 'https://github.com/litara-app/litara';
export const repoBranch = 'main';
/** The path the site is served under, such as /litara on GitHub Pages. */
export const basePath = process.env.NEXT_PUBLIC_BASE_PATH ?? '';

/** The repository file a page is rendered from, for "Edit on GitHub". */
export function sourceUrl(docsPath: string) {
  return `${repoUrl}/blob/${repoBranch}/docs/${docsPath}`;
}
