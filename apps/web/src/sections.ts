import { PROVIDERS } from "./admin/providers";
import { LETTERINGS, SPINES, THEMES } from "./ui/ThemeProvider";

/*
 * The parts of long settings and tools pages, for search and for each page's "On this page" margin (ADR-0142).
 *
 * Each page uses the same id and title in its `ContentsSection`, so a search result links to `<path>#<id>` and lands on
 * the part that matched. `text` is the section's own description and `settings` the labels of what can be set or done
 * there: search matches on them and shows the line that matched. Keep them in step with the page; the page tests check
 * that each id and title is on the page.
 */

export interface SectionDef {
  id: string;
  title: string;
  /** What the section is for, as the page says it. */
  text: string;
  /** Labels of its switches, fields and buttons. */
  settings: string[];
  keywords?: string[];
}

export interface PageSections {
  path: string;
  /** Where the page lives, for the search breadcrumb. A library page's crumb is completed with the library's name. */
  crumb: string;
  admin: boolean;
  /** "library": the page is per library, at `path` with `:libraryId` filled in. */
  scope?: "library";
  sections: SectionDef[];
}

export const METADATA_SECTIONS = {
  sources: {
    id: "sources", title: "Sources",
    text: "Which online sources look up books and audiobooks, in which order, and their API keys.",
    settings: [...PROVIDERS.map((p) => p.label), "API key", "Order", "Use the best title-and-author match"],
    keywords: ["providers", "lookup", "isbn", "asin", "token"],
  },
  libraries: {
    id: "online-libraries", title: "Libraries allowed to look up online",
    text: "Nothing about a library is looked up online until it is allowed here.",
    settings: ["Allow a library"], keywords: ["privacy", "online lookup"],
  },
  fieldRules: {
    id: "field-rules", title: "Field rules for a full scan",
    text: "What a scan may set and from which sources, for all libraries or one library.",
    settings: ["All libraries", "Find a field", "Show only overrides", "Source order", "Add a source", "Leave alone", "Fill if empty", "Also replace online values", "Also replace file and sidecar values"],
    keywords: ["fields", "overrides", "per library"],
  },
  scan: {
    id: "full-scan", title: "Full metadata scan",
    text: "Looks up every ebook and audiobook with the sources and applies the field rules. Uncertain matches wait for you.",
    settings: ["Start full scan", "Cancel scan", "Waiting for you", "Scan history"],
    keywords: ["rescan", "refresh metadata", "bulk"],
  },
} satisfies Record<string, SectionDef>;

export const LIBRARY_SECTIONS = {
  root: {
    id: "root", title: "Root folder",
    text: "Where the library's files are, its mode and whether Litara can write there.",
    settings: ["Mode", "Follow symlinks", "In-file write backups"], keywords: ["path", "health", "managed", "index"],
  },
  icon: { id: "sidebar-icon", title: "Sidebar icon", text: "The icon beside the library in the sidebar.", settings: ["Library icon", "Use the default icon"] },
  scans: {
    id: "scans", title: "Scans",
    text: "Look for new, changed and missing files in this library now.",
    settings: ["Scan now", "Also re-hash every file (verify)", "Scan history"], keywords: ["rescan", "refresh"],
  },
  attention: {
    id: "needs-attention", title: "Needs attention",
    text: "Questions the scanner has about this library's files.", settings: ["Answer them"], keywords: ["reviews", "questions"],
  },
  bookDrop: {
    id: "book-drop", title: "Book drop",
    text: "Files put in the server's book drop folder, or uploaded here, wait to be imported into this library.",
    settings: ["Upload a book", "Plan an import"], keywords: ["upload", "drop folder"],
  },
  import: {
    id: "import", title: "Import (copy only)",
    text: "Copy books from a folder on the server into this library. The source folder is never modified.",
    settings: ["Source folder on the server", "Preview import"], keywords: ["copy", "add books"],
  },
  writeback: {
    id: "write-back", title: "Metadata write-back",
    text: "Editing metadata in Litara never changes your files; a sidecar JSON export needs your approval of the exact diff.",
    settings: ["Recording ID for a sidecar export", "Preview sidecar"], keywords: ["sidecar", "write to files", "tags"],
  },
} satisfies Record<string, SectionDef>;

export const INTEGRATION_SECTIONS = {
  webReader: {
    id: "web-reader", title: "Web reader",
    text: "Reads EPUB, FB2, MOBI/AZW3 and PDF books in the browser.",
    settings: ["Turn the web reader on", "Turn the web reader off"], keywords: ["reader", "browser", "security"],
  },
  services: {
    id: "services", title: "Services",
    text: "All three start turned off. A turned-off service refuses every request, even with a valid credential.",
    settings: ["OPDS catalog and downloads", "Email delivery", "KOReader progress sync", "Largest file that can be emailed (MiB)", "Emails per person per hour"],
    keywords: ["opds", "koreader", "limits"],
  },
  agents: {
    id: "agents", title: "AI agents (MCP)",
    text: "Lets people connect AI apps such as Claude over MCP. Off by default.",
    settings: ["Let people connect AI apps over MCP", "MCP address", "Who may allow each thing", "Connections", "Revoke"],
    keywords: ["mcp", "ai", "agent", "claude", "oauth", "automation"],
  },
  guides: {
    id: "guide-links", title: "Guide links",
    text: "A small mark beside each page title opens that feature's guide in the Litara documentation. On by default.",
    settings: ["Show guide links beside page titles"], keywords: ["help", "docs", "documentation", "guide", "manual"],
  },
  progress: {
    id: "progress-bar", title: "Progress on covers",
    text: "What covers show for a title someone is reading as an ebook and listening to as an audiobook at once. Whichever is further along by default.",
    settings: ["Default for reading and listening at once", "Whichever is further along", "Whichever I used last", "Always the ebook", "Always the audiobook", "Both, as two lines", "No progress bar"],
    keywords: ["progress", "reading", "listening", "audiobook", "cover", "bar"],
  },
  mail: {
    id: "server-mail", title: "Server mail transport",
    text: "Used when a person chooses the server to send a file. Only administrators can change it.",
    settings: ["Enabled", "Mail server host", "Port", "Connection security", "From address", "Username", "Save settings", "Test saved settings"], keywords: ["smtp", "email"],
  },
} satisfies Record<string, SectionDef>;

export const EMAIL_SECTIONS = {
  transport: {
    id: "own-mail", title: "Your own mail transport",
    text: "Optional. Lets you send files through your own mail account.",
    settings: ["Enabled", "Mail server host", "Port", "Connection security", "From address", "Username", "Save settings", "Test saved settings"], keywords: ["smtp"],
  },
  recipients: {
    id: "recipients", title: "Saved recipients",
    text: "Only you can see these. A file is only ever sent to a recipient you pick for that send.",
    settings: ["Name", "Email address", "Add recipient"], keywords: ["kindle", "address"],
  },
  history: {
    id: "deliveries", title: "Delivery history",
    text: "Files you have sent, and whether the next mail server accepted them.",
    settings: ["Send again", "Cancel"], keywords: ["sent", "resend"],
  },
} satisfies Record<string, SectionDef>;

export const APPEARANCE_SECTIONS = {
  theme: { id: "theme", title: "Theme", text: "Reading Room or Clean.", settings: THEMES.map((t) => t.label), keywords: ["look", "style"] },
  lettering: { id: "lettering", title: "Lettering", text: "The typefaces of the Reading Room.", settings: LETTERINGS.map((l) => l.label), keywords: ["font", "typeface"] },
  spine: { id: "book-spine", title: "Book spine", text: "The shaded spine down the left edge of each cover.", settings: SPINES.map((s) => s.label), keywords: ["cover", "covers", "shadow", "binding"] },
  progress: {
    id: "progress-bar", title: "Progress on covers",
    text: "The line along the foot of a cover, and which place it shows when you read the ebook and listen to the audiobook at once.",
    settings: ["Reading and listening at once", "Server default", "Whichever is further along", "Whichever I used last", "Always the ebook", "Always the audiobook", "Both, as two lines", "No progress bar"],
    keywords: ["progress", "reading", "listening", "audiobook", "cover", "bar"],
  },
  signIn: { id: "sign-in-background", title: "Sign-in background", text: "The backdrop behind the sign-in screen.", settings: ["Surprise me", "Preview sign-in"], keywords: ["login", "scene"] },
} satisfies Record<string, SectionDef>;

export const PAGE_SECTIONS: PageSections[] = [
  { path: "/admin/metadata", crumb: "Admin › Setup › Metadata", admin: true, sections: Object.values(METADATA_SECTIONS) },
  // The book drop shows only on a managed library with the drop turned on, which the library list does not say.
  { path: "/admin/libraries/:libraryId", crumb: "Admin › Setup › Libraries", admin: true, scope: "library", sections: Object.values(LIBRARY_SECTIONS).filter((s) => s.id !== "book-drop") },
  { path: "/admin/integrations", crumb: "Admin › Setup › Integrations", admin: true, sections: Object.values(INTEGRATION_SECTIONS) },
  { path: "/settings/email", crumb: "Settings › Email", admin: false, sections: Object.values(EMAIL_SECTIONS) },
  { path: "/settings", crumb: "Settings › Appearance", admin: false, sections: Object.values(APPEARANCE_SECTIONS) },
];
