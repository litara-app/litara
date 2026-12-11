// The web app's names for the server's wire types. The shapes come from schema.gen.ts, which is generated from the
// server's OpenAPI document (npm run gen:api); do not write a wire shape here by hand.
import type { WireFilter } from "../pages/filter/filterTree";
import type * as S from "./schema.gen";

/**
 * The document marks every list as nullable because that is how the server's OpenAPI library describes a Go slice.
 * The server sends empty lists, and the web app has always relied on that, so this is the one place it is assumed.
 */
export type Wire<T> =
  T extends readonly (infer E)[] ? Wire<E>[] :
  T extends object ? { [K in keyof T]: [Extract<NonNullable<T[K]>, readonly unknown[]>] extends [never] ? Wire<T[K]> : Wire<NonNullable<T[K]>> } :
  T;

export type User = Wire<S.User>;
export type BrowserSession = Wire<Pick<S.BrowserSession, "user" | "csrfToken">>;
/** The envelope every paginated list uses. */
export interface Page<T> { items: T[]; total: number; page: number; size: number }
export type Library = Wire<S.Library>;

export type Title = Wire<S.Title>;
export type TitleDetail = Wire<S.TitleDetail>;
export type RecordingLink = Wire<S.RecordingLink>;

export type Capability = Wire<S.Capability>;
export type Edition = Wire<S.Edition>;

/** A smart shelf's filter is the library search filter tree (ADR-0107), which filterTree types more closely. */
export type ShelfData = Omit<Wire<S.ShelfData>, "filter"> & { filter: WireFilter | null };
export type Shelf = Omit<Wire<S.Shelf>, "data"> & { data: ShelfData | null };

export type ProblemBody = Partial<Wire<S.Problem>> & Record<string, unknown>;

export type Locator = Wire<S.Locator>;
export type Anchor = Wire<S.EditionAnchor>;
export type PositionState = Wire<S.ReadingPositionState>;
export type ReaderSnapshot = Wire<S.ReaderSnapshot>;
export type Selection = Wire<S.Selection>;
export type AnnotationData = Wire<S.AnnotationData>;
export type Annotation = Wire<S.Annotation>;

/** An edition's or a recording's metadata field. The lock (ADR-0097) is separate from the source. */
export type MetadataField = Omit<Wire<S.MetadataField>, "field" | "source" | "conflicts"> & {
  field: string; source: string; conflicts?: { source: string; value: unknown }[];
};
/** An edition's or a recording's metadata. A save sends revision back as its base revision. */
export interface MetadataReport { editionId?: string; revision: string; fields: MetadataField[] }

export type RecordingFile = Pick<AudioFile, "id" | "contentVersion" | "sequence" | "filename">;
export type RecordingSnapshot = Pick<AudioRecording, "id" | "titleId" | "libraryId" | "title" | "layoutRevision"> & { files: RecordingFile[] };

export type RepairOutput = Wire<S.RepairOutput>;
export type RepairPlan = Wire<S.RepairPlan>;

export type ScanRun = Wire<S.ScanRun>;
export type SetupStatus = Wire<S.SetupStatus>;
export type FolderList = Wire<S.FolderList>;
export type WriteTest = Wire<S.WriteTest>;
export type SetupResult = Wire<S.SetupResult>;
export type Review = Wire<S.Review>;
export type ReviewResolution = Wire<S.ReviewResolution>;
export type AttentionList = Wire<S.AttentionList>;
export type AttentionItem = Wire<S.AttentionItem>;
export type AttentionBook = Wire<S.AttentionBook>;
export type ToolMember = Wire<S.ToolMember>;
export type MissingFileList = Wire<S.MissingFileList>;
export type DuplicateGroupList = Wire<S.DuplicateGroupList>;
export type DetailsFileList = Wire<S.DetailsFileList>;
export type ChapterHealthList = Wire<S.ChapterHealthList>;
export type LibraryDetail = Wire<S.LibraryDetail>;
export type ProviderKey = Wire<S.ProviderKey>;
export type ProviderKeyList = Wire<S.ProviderKeyList>;
export type MetadataSettings = Wire<S.MetadataSettings>;
export type MetadataFieldRule = Wire<S.MetadataFieldRule>;
export type LibraryFieldRules = Wire<S.LibraryFieldRules>;
export type MetadataScan = Wire<S.MetadataScan>;
export type MetadataScanItem = Wire<S.MetadataScanItem>;

export type AudioFile = Wire<S.File>;
export type AudioChapter = Wire<S.Chapter>;
export type AudioRecording = Wire<S.Recording>;
export type AudioPosition = Wire<S.Position>;
export type AudioPositionState = Wire<S.PositionState>;

/** One stretch of listening by this account (ADR-0109). */
export type ListeningSession = Wire<S.ListeningSession>;
/** A bookmarked place in an audiobook, and a change to one that waits for the listener's choice (ADR-0110). */
export type AudioBookmark = Omit<Wire<S.AudioBookmark>, "data"> & { data: AudioBookmarkData | null };
export type AudioBookmarkData = Wire<S.AudioBookmarkData>;
export type AudioBookmarkConflict = Omit<Wire<S.AudioBookmarkConflict>, "candidate"> & { candidate: AudioBookmarkData | null };

/** One stretch of reading by this account (ADR-0092). */
export type ReadingSession = Wire<S.ReadingSession>;
/** An ebook completion event (GET /titles/{id}/reading-history). */
export type ReadingEvent = Wire<S.ReadingHistoryEntry>;
/** An audiobook completion event (GET /titles/{id}/history). */
export type ListeningEvent = Wire<S.HistoryEntry>;

/** Effective descriptive metadata of one edition (ADR-0081). */
export type EditionDetails = Wire<S.EditionDetails>;
/** The caller's private rating, review and reading dates for a title (ADR-0081). Dates in `data` are overrides. */
export type PersonalData = Wire<S.TitlePersonalData>;
export type TitlePersonal = Wire<S.TitlePersonal>;
export type RecordingDetails = Wire<S.RecordingDetails>;

/** One row of the library table (GET /titles). */
export type TitleRow = Wire<S.TitleRow>;

/** Where a cover came from (ADR-0086). "none" means the files hold no cover, so the generated placeholder shows. */
export type CoverSlot = Wire<S.CoverSlot>;
export type TitleCovers = Wire<S.TitleCovers>;
export type CoverSearchResult = Wire<S.CoverSearchResult>;

export type ProviderCandidate = Wire<S.ProviderCandidate>;
export type ProviderResult = Wire<S.ProviderResult>;
export type AutoFillResult = Wire<S.AutoFillResult>;
export type CandidateSeries = Wire<S.CandidateSeries>;
export type ProviderSearchResults = Wire<S.ProviderSearchResults>;
export type BookDrop = Wire<S.BookDrop>;
export type BookDropFile = Wire<S.BookDropFile>;
export type BookDropProviderResults = Wire<S.BookDropProviderResults>;

/** One place this account is signed in (GET /sessions). current marks the session making the request. */
export type DeviceSession = Wire<S.Session>;

/** The caller's yearly goal in books and how far they are (ADR-0124). */
export type ReadingGoal = Wire<S.ReadingGoal>;

/** GET /stats/library (ADR-0125): the visible collection counted by genre, format, publication decade and year, and page count. */
export type LibraryStats = Wire<S.LibraryStats>;

/** GET /stats/reading (ADR-0098): the caller's own ebook reading by local day, with totals and streaks. */
export type ReadingStats = Wire<S.ReadingStats>;

/* Physical books (ADR-0116). */
export type PhysicalCopy = Wire<S.PhysicalCopy>;
export type CopyDetails = Wire<S.CopyDetails>;
export type NewPaperTitle = Wire<S.NewPaperTitle>;
export type PaperLookupResults = Wire<S.PaperLookupResults>;
export type PaperTitleMatch = Wire<S.PaperTitleMatch>;
export type PaperReading = Wire<S.PaperReading>;
export type PaperEvent = Wire<S.PaperHistoryEntry>;
export type CopyLocations = Wire<S.CopyLocations>;
export type PaperImport = Wire<S.PaperImport>;
export type PaperImports = Wire<S.PaperImports>;
export type PaperImportRow = Wire<S.PaperImportRow>;
export type PaperImportRows = Wire<S.PaperImportRows>;

/** One live annotation with its book, from the annotations hub (ADR-0099). */
export type AnnotationHubItem = Wire<S.AnnotationHubItem>;
/** A book with live annotations, for the hub's book filter. */
export type AnnotationHubTitle = Wire<S.AnnotationHubTitle>;

// Podcasts (ADR-0126).
export type Podcast = Wire<S.Podcast>;
export type PodcastEpisode = Wire<S.PodcastEpisode>;
export type PodcastEpisodeList = Wire<S.PodcastEpisodeList>;
export type PodcastSettings = Wire<S.PodcastSettings>;
export type OPMLImportResult = Wire<S.OPMLImportResult>;
export type PodcastStorageScan = Wire<S.PodcastStorageScan>;
export type SkippedPodcastFolder = Wire<S.SkippedPodcastFolder>;
export type PodcastFeedAdded = Wire<S.PodcastFeedAdded>;

// The web reader switch (ADR-0131).
export type WebReader = Wire<S.WebReader>;
export type GuideLinks = Wire<S.GuideLinks>;
// The running version and the update check (ADR-0171).
export type ServerVersion = Wire<S.ServerVersion>;
export type UpdateStatus = Wire<S.UpdateStatus>;
export type WebReaderSettings = Wire<S.WebReaderSettings>;
/** Series an automatic lookup could not match with confidence (ADR-0150). */
export type SeriesToConfirmList = Wire<S.SeriesToConfirmList>;
export type SeriesSuggestion = Wire<S.SeriesSuggestion>;
export type AlsoInSeries = Wire<S.AlsoInSeries>;
export type TitleAlsoIn = Wire<S.TitleAlsoIn>;
export type SeriesAlsoIn = Wire<S.SeriesAlsoIn>;
export type MatchedSeriesList = Wire<S.MatchedSeriesList>;
export type TitleProgress = Wire<S.TitleProgress>;
export type ProgressBarSettings = Wire<S.ProgressBarSettings>;
