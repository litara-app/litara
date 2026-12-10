import { lazy, Suspense } from "react";
import { Navigate, Outlet, Route, Routes, useLocation } from "react-router";
import { useAuth } from "./auth/session";
import { ListenPage } from "./audio/ListenPage";
import { PlayerProvider } from "./audio/PlayerProvider";
import { AdminLayout } from "./admin/AdminLayout";
import { AboutPage } from "./admin/AboutPage";
import { LibrariesPage, LibraryAdminPage } from "./admin/LibrariesPage";
import { RepairPage, RepairPlanPage } from "./admin/RepairPage";
import { ToolsLayout } from "./admin/ToolsLayout";
import { ChapterHealthPage, DetailsFilesPage, DuplicatesPage, MissingFilesPage, SeriesToConfirmPage } from "./admin/ToolsLists";
import { ScansPage } from "./admin/ScansPage";
import { SchedulePage } from "./admin/SchedulePage";
import { AttentionPage } from "./admin/AttentionPage";
import { AgentActivityPage } from "./admin/AgentActivityPage";
import { IntegrationsPage } from "./admin/IntegrationsPage";
import { MetadataPage } from "./admin/MetadataPage";
import { UsersPage } from "./admin/UsersPage";
import { BookDropPage } from "./admin/BookDropPage";
import { EditionPage } from "./pages/EditionPage";
import { LibraryPage } from "./pages/LibraryPage";
import { LoginPage } from "./pages/LoginPage";
import { SetupPage } from "./pages/SetupPage";
import { ShelfPage } from "./pages/ShelfPage";
import { ShelvesPage } from "./pages/ShelvesPage";
import { LibraryStatsPage } from "./pages/LibraryStatsPage";
import { StatsPage } from "./pages/StatsPage";
import { AuthorPage, AuthorsPage, SeriesListPage, SeriesPage } from "./pages/directories/DirectoryPages";
import { ComingSoonPage } from "./pages/coming/ComingSoonPage";
import { AnnotationsPage } from "./pages/annotations/AnnotationsPage";
import { TitlePage } from "./pages/TitlePage";
import { PaperImportPage, PaperImportsPage } from "./pages/paper/PaperImportPage";
import { PodcastPage } from "./pages/podcasts/PodcastPage";
import { PodcastsPage } from "./pages/podcasts/PodcastsPage";
import { PendingPage } from "./pending/PendingPage";
import { AppearancePage } from "./settings/AppearancePage";
import { CredentialsPage } from "./settings/CredentialsPage";
import { ConnectedAppsPage } from "./settings/ConnectedAppsPage";
import { ConsentPage } from "./agents/ConsentPage";
import { DevicesPage } from "./settings/DevicesPage";
import { EmailPage } from "./settings/EmailPage";
import { KoReaderPage } from "./settings/KoReaderPage";
import { HardcoverPage } from "./settings/HardcoverPage";
import { NotificationsPage } from "./settings/NotificationsPage";
import { SettingsLayout } from "./settings/SettingsLayout";
import { ReaderPage } from "./reader/ReaderPage";
import { Busy } from "./ui/common";
import { AccessGuard } from "./ui/AccessGuard";
import { Shell } from "./ui/Shell";

// Compiled only for proof builds; tree-shaken from production.
const ProofPage = import.meta.env.VITE_READER_PROOF
  ? lazy(() => import("./reader/ProofPage").then((m) => ({ default: m.ProofPage })))
  : null;

function RequireAuth({ shell = true }: { shell?: boolean }) {
  const { user, loading } = useAuth();
  const loc = useLocation();
  if (loading) return <Busy />;
  if (!user) return <Navigate to="/login" replace state={{ from: loc.pathname + loc.search }} />;
  return <AccessGuard>{shell ? <Shell /> : <main id="main"><Outlet /></main>}</AccessGuard>;
}

// The in-browser reader, annotations UI, audio player, administration and
// review screens arrive in later T005 milestones; this is not a complete app.
/** Metadata moved from Tools to Setup (ADR-0146); old links and bookmarks still land on the same section. */
function MovedToSetup() {
  const loc = useLocation();
  return <Navigate to={`/admin/metadata${loc.search}${loc.hash}`} replace />;
}

export function App() {
  return (
    <Suspense fallback={null}>
      <PlayerProvider>
      <Routes>
        {ProofPage && <Route path="/read/proof" element={<ProofPage />} />}
        <Route path="/login" element={<LoginPage />} />
        <Route path="/setup" element={<SetupPage />} />
        <Route element={<RequireAuth shell={false} />}>
          <Route path="read/:editionId" element={<ReaderPage />} />
          <Route path="oauth/authorize" element={<ConsentPage />} />
        </Route>
        <Route element={<RequireAuth />}>
          <Route path="listen/:recordingId" element={<ListenPage />} />
          <Route index element={<LibraryPage />} />
          <Route path="titles/:titleId" element={<TitlePage />} />
          <Route path="paper-imports" element={<PaperImportsPage />} />
          <Route path="paper-imports/:importId" element={<PaperImportPage />} />
          <Route path="editions/:editionId" element={<EditionPage />} />
          <Route path="pending" element={<PendingPage />} />
          <Route path="shelves" element={<ShelvesPage />} />
          <Route path="authors" element={<AuthorsPage />} />
          <Route path="authors/:name" element={<AuthorPage />} />
          <Route path="series" element={<SeriesListPage />} />
          <Route path="series/:name" element={<SeriesPage />} />
          <Route path="coming" element={<ComingSoonPage />} />
          <Route path="podcasts" element={<PodcastsPage />} />
          <Route path="podcasts/:podcastId" element={<PodcastPage />} />
          <Route path="stats" element={<StatsPage />} />
          <Route path="stats/library" element={<LibraryStatsPage />} />
          <Route path="annotations" element={<AnnotationsPage />} />
          <Route path="shelves/:shelfId" element={<ShelfPage />} />
          <Route path="settings" element={<SettingsLayout />}>
            <Route index element={<AppearancePage />} />
            <Route path="devices" element={<DevicesPage />} />
            <Route path="credentials" element={<CredentialsPage />} />
            <Route path="connected-apps" element={<ConnectedAppsPage />} />
            <Route path="email" element={<EmailPage />} />
            <Route path="koreader" element={<KoReaderPage />} />
            <Route path="hardcover" element={<HardcoverPage />} />
            <Route path="notifications" element={<NotificationsPage />} />
          </Route>
          <Route path="admin" element={<AdminLayout />}>
            <Route index element={<UsersPage />} />
            <Route path="libraries" element={<LibrariesPage />} />
            <Route path="libraries/:libraryId" element={<LibraryAdminPage />} />
            <Route path="integrations" element={<IntegrationsPage />} />
            <Route path="metadata" element={<MetadataPage />} />
            <Route path="book-drop" element={<BookDropPage />} />
            <Route path="about" element={<AboutPage />} />
          </Route>
          <Route path="tools" element={<ToolsLayout />}>
            <Route index element={<Navigate to="attention" replace />} />
            <Route path="attention" element={<AttentionPage />} />
            <Route path="scans" element={<ScansPage />} />
            <Route path="schedule" element={<SchedulePage />} />
            <Route path="metadata" element={<MovedToSetup />} />
            <Route path="duplicates" element={<DuplicatesPage />} />
            <Route path="missing-files" element={<MissingFilesPage />} />
            <Route path="series" element={<SeriesToConfirmPage />} />
            <Route path="details-files" element={<DetailsFilesPage />} />
            <Route path="chapter-health" element={<ChapterHealthPage />} />
            <Route path="repairs" element={<RepairPage />} />
            <Route path="repairs/:planId" element={<RepairPlanPage />} />
            <Route path="agent-activity" element={<AgentActivityPage />} />
          </Route>
          <Route path="*" element={<Navigate to="/" replace />} />
        </Route>
      </Routes>
      </PlayerProvider>
    </Suspense>
  );
}
