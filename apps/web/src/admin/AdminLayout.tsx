import { Outlet } from "react-router";
import { useAuth } from "../auth/session";
import { Alert, NavTabs, Page, PageHeader } from "../ui";
import { useAttentionCount } from "./AttentionPage";

const SECTIONS = (waiting?: number) => [
  { to: "/admin", label: "Users", end: true },
  { to: "/admin/libraries", label: "Libraries" },
  { to: "/admin/attention", label: waiting ? `Needs attention (${waiting})` : "Needs attention" },
  { to: "/admin/metadata", label: "Metadata" },
  { to: "/admin/repairs", label: "Recording repair" },
  { to: "/admin/integrations", label: "Integrations" },
];

function Sections() {
  return <NavTabs label="Administration sections" items={SECTIONS(useAttentionCount())} />;
}

// Administration is for administrators only; the server enforces this on every
// route (administrator AND a library grant), this guard only avoids dead ends.
export function AdminLayout() {
  const { user } = useAuth();
  if (!user?.isAdmin) return <Page><Alert tone="danger" title="Administrators only">Your account is not an administrator.</Alert></Page>;
  return (
    <Page>
      <PageHeader title="Administration" />
      <Sections />
      <Outlet />
    </Page>
  );
}
