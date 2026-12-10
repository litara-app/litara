import { Outlet } from "react-router";
import { useAuth } from "../auth/session";
import { StorageAlert } from "./StorageAlert";
import { icons, Alert, NavTabs, Page, PageHeader } from "../ui";
import { useAttentionCount } from "./AttentionPage";

const SECTIONS = (waiting?: number) => [
  { to: "/tools/attention", label: waiting ? `Needs attention (${waiting})` : "Needs attention" },
  { to: "/tools/scans", label: "Scans" },
  { to: "/tools/schedule", label: "Schedule" },
  { to: "/tools/duplicates", label: "Duplicate books" },
  { to: "/tools/missing-files", label: "Missing files" },
  { to: "/tools/details-files", label: "Details files" },
  { to: "/tools/chapter-health", label: "Chapter health" },
  { to: "/tools/series", label: "Series to confirm" },
  { to: "/tools/repairs", label: "Recording repair" },
  { to: "/tools/agent-activity", label: "Agent activity" },
];

function Sections() {
  return <NavTabs label="Upkeep sections" items={SECTIONS(useAttentionCount())} />;
}

// Upkeep (the Tools area of ADR-0136) is the administrators' work lists: what fills up as files change and needs going
// through. What is set once is under Setup (ADR-0146). The server enforces administrator access on every route.
export function ToolsLayout() {
  const { user } = useAuth();
  if (!user?.isAdmin) return <Page><Alert tone="danger" title="Administrators only">Your account is not an administrator.</Alert></Page>;
  return (
    <Page>
      <PageHeader title="Upkeep" eyebrow={<>{icons.key}Admin</>} />
      <StorageAlert />
      <Sections />
      <Outlet />
    </Page>
  );
}
