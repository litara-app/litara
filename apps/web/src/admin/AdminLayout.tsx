import { Outlet } from "react-router";
import { useAuth } from "../auth/session";
import { StorageAlert } from "./StorageAlert";
import { icons, Alert, NavTabs, Page, PageHeader } from "../ui";

const SECTIONS = () => [
  { to: "/admin", label: "Users", end: true },
  { to: "/admin/libraries", label: "Libraries" },
  { to: "/admin/integrations", label: "Integrations" },
  { to: "/admin/metadata", label: "Metadata" },
  { to: "/admin/book-drop", label: "Book drop" },
  { to: "/admin/about", label: "About" },
];

function Sections() {
  return <NavTabs label="Setup sections" items={SECTIONS()} />;
}

// Setup (formerly Administration) is what administrators set once: users, libraries, integrations, metadata sources
// and the book drop switch (ADR-0146, ADR-0157). It is for administrators only; the server enforces this on every
// route (administrator AND a library grant), this guard only avoids dead ends.
export function AdminLayout() {
  const { user } = useAuth();
  if (!user?.isAdmin) return <Page><Alert tone="danger" title="Administrators only">Your account is not an administrator.</Alert></Page>;
  return (
    <Page>
      <PageHeader title="Setup" eyebrow={<>{icons.key}Admin</>} />
      <StorageAlert />
      <Sections />
      <Outlet />
    </Page>
  );
}
