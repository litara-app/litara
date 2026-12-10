import { createContext, useContext } from "react";
import { matchPath } from "react-router";

/**
 * Links from the web app to the Litara documentation (ADR-0158). The docs site is the static Fuma Docs build of
 * ADR-0135 at the project's GitHub Pages address; every feature guide lives under its `guides/` path, so the site
 * must serve each slug below.
 */
export const DOCS_HOME = "https://litara-app.github.io/litara/";
export const REPO_URL = "https://github.com/litara-app/litara";

export type Guide = { name: string; url: string };

/** Each page's guide: a route pattern, the guide's path under guides/, and its name for the tooltip. */
const GUIDES: [pattern: string, slug: string, name: string][] = [
  ["/", "library", "Library"],
  ["/paper-imports", "paper-books", "Paper books"],
  ["/paper-imports/:importId", "paper-books", "Paper books"],
  ["/editions/:editionId", "editions", "Editions"],
  ["/pending", "pending-changes", "Pending changes"],
  ["/shelves", "shelves", "Shelves"],
  ["/shelves/:shelfId", "shelves", "Shelves"],
  ["/authors", "authors", "Authors"],
  ["/authors/:name", "authors", "Authors"],
  ["/series", "series", "Series"],
  ["/series/:name", "series", "Series"],
  ["/coming", "coming-soon", "Coming soon"],
  ["/podcasts", "podcasts", "Podcasts"],
  ["/podcasts/:podcastId", "podcasts", "Podcasts"],
  ["/stats", "reading-stats", "Reading stats"],
  ["/stats/library", "library-stats", "Library stats"],
  ["/annotations", "annotations", "Highlights and notes"],
  ["/settings", "appearance", "Appearance"],
  ["/settings/devices", "devices", "Devices"],
  ["/settings/credentials", "credentials", "Credentials"],
  ["/settings/connected-apps", "connected-apps", "Connected apps"],
  ["/settings/email", "email-delivery", "Email delivery"],
  ["/settings/hardcover", "hardcover", "Hardcover"],
  ["/settings/koreader", "koreader", "KOReader sync"],
  ["/settings/notifications", "notifications", "Notifications"],
  ["/admin", "users", "Users"],
  ["/admin/libraries", "libraries", "Libraries"],
  ["/admin/libraries/:libraryId", "libraries", "Libraries"],
  ["/admin/integrations", "integrations", "Integrations"],
  ["/admin/metadata", "metadata-sources", "Metadata sources"],
  ["/admin/book-drop", "book-drop", "Book drop"],
  ["/admin/about", "updates", "Version and updates"],
  ["/tools/attention", "upkeep/attention", "Needs attention"],
  ["/tools/scans", "upkeep/scans", "Scans"],
  ["/tools/schedule", "upkeep/schedule", "Schedule"],
  ["/tools/duplicates", "upkeep/duplicates", "Duplicates"],
  ["/tools/missing-files", "upkeep/missing-files", "Missing files"],
  ["/tools/series", "upkeep/series", "Series to confirm"],
  ["/tools/details-files", "upkeep/details-files", "Details files"],
  ["/tools/chapter-health", "upkeep/chapter-health", "Chapter health"],
  ["/tools/repairs", "upkeep/repairs", "Repairs"],
  ["/tools/repairs/:planId", "upkeep/repairs", "Repairs"],
  ["/tools/agent-activity", "upkeep/agent-activity", "Agent activity"],
];

/** The guide for a page, or undefined for a page without one. */
export function guideFor(pathname: string): Guide | undefined {
  const hit = GUIDES.find(([pattern]) => matchPath({ path: pattern, end: true }, pathname));
  return hit && { name: hit[2], url: `${DOCS_HOME}guides/${hit[1]}` };
}

/** Whether guide links show beside page titles: the administrator's switch, read by the shell. Off until known. */
export const GuideLinksOn = createContext(false);
export const useGuideLinksOn = () => useContext(GuideLinksOn);
