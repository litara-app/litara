import { Outlet } from "react-router";
import { useAuth } from "../auth/session";
import { Alert, NavTabs, Page, PageHeader } from "../ui";
import { useAttentionCount } from "./AttentionPage";

const SECTIONS = (waiting?: number) => [
  { to: "/tools/attention", label: waiting ? `Needs attention (${waiting})` : "Needs attention" },
  { to: "/tools/scans", label: "Scans" },
  { to: "/tools/metadata", label: "Metadata" },
  { to: "/tools/duplicates", label: "Duplicate books" },
  { to: "/tools/missing-files", label: "Missing files" },
  { to: "/tools/details-files", label: "Details files" },
  { to: "/tools/chapter-health", label: "Chapter health" },
  { to: "/tools/repairs", label: "Recording repair" },
];

function Sections() {
  return <NavTabs label="Tools sections" items={SECTIONS(useAttentionCount())} />;
}

// Tools are for administrators; the server enforces this on every route (ADR-0136).
export function ToolsLayout() {
  const { user } = useAuth();
  if (!user?.isAdmin) return <Page><Alert tone="danger" title="Administrators only">Your account is not an administrator.</Alert></Page>;
  return (
    <Page>
      <PageHeader title="Tools" />
      <Sections />
      <Outlet />
    </Page>
  );
}
