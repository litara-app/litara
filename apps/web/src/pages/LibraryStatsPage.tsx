import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { get } from "../api/client";
import type { LibraryStats } from "../api/types";
import { useTheme } from "../ui/ThemeProvider";
import { icons, AlmanacChart, BarChart, Busy, Button, Card, ErrorBox, ShelfChart, NavTabs, Page, PageHeader, Row, Stack, Table, TBody, TD, Text, TextLink, TH, THead, TR, type Bar } from "../ui";
import { decadeLink, formatLink, genreLink, pagesLink, yearLink } from "./statsLinks";

/**
 * The years from the first to the last, so a quiet year shows as a gap and not as two neighbours, but only in decades
 * that have a title: a stray early date (a misread "0101") would otherwise fill the timeline with empty centuries.
 */
export function yearBars(years: LibraryStats["years"]): Bar[] {
  if (years.length === 0) return [];
  const byYear = new Map(years.map((y) => [y.year, y.count]));
  const decades = new Set(years.filter((y) => y.count > 0).map((y) => Math.floor(y.year / 10)));
  const first = years[0]!.year, last = years[years.length - 1]!.year;
  const out: Bar[] = [];
  for (let y = first; y <= last; y++) {
    if (!decades.has(Math.floor(y / 10))) { y = (Math.floor(y / 10) + 1) * 10 - 1; continue; }
    out.push({ label: String(y), value: byYear.get(y) ?? 0 });
  }
  return out;
}

const plural = (n: number, one: string, many: string) => `${n.toLocaleString()} ${n === 1 ? one : many}`;
const formatName = (f: string) => (f === "audio" ? "Audiobook" : f === "paper" ? "Paper" : f.toUpperCase());

function Tile({ value, label }: { value: string; label: string }) {
  return <div className="lt-stat-tile"><span className="lt-stat-value">{value}</span><span className="lt-stat-label">{label}</span></div>;
}

/** One chart on a card, with its table behind a button for keyboard and screen-reader use. */
function ChartCard({ title, note, bars, unit, kind = "ledger", empty, testId }: {
  title: string; note?: string; bars: Bar[]; unit: string; kind?: "ledger" | "shelf" | "almanac"; empty: string; testId: string;
}) {
  const { theme } = useTheme();
  // The clean theme keeps its graphics plain: the bookshelf is a Reading Room ornament, so clean draws those bars instead.
  const Chart = kind === "shelf" && theme !== "clean" ? ShelfChart : kind === "almanac" ? AlmanacChart : BarChart;
  const [asTable, setAsTable] = useState(false);
  return (
    <Card framed data-testid={testId}>
      <Stack gap="sm">
        <Row justify="between">
          <Text strong>{title}</Text>
          {bars.length > 0 && <Button size="sm" icon={asTable ? icons.stats : icons.list} onClick={() => setAsTable((v) => !v)}>{asTable ? "Show as chart" : "Show as table"}</Button>}
        </Row>
        {bars.length === 0 ? <Text size="sm" tone="dim">{empty}</Text>
          : asTable ? (
            <Table label={`${title} as a table`}>
              <THead><TR><TH>{unit}</TH><TH>Titles</TH></TR></THead>
              <TBody>{bars.map((b) => <TR key={b.label}><TD>{b.to ? <TextLink to={b.to}>{b.label}</TextLink> : b.label}</TD><TD>{b.value.toLocaleString()}</TD></TR>)}</TBody>
            </Table>
          ) : kind === "almanac" ? <AlmanacChart bars={bars} label={title} decadeTo={decadeLink} /> : <Chart bars={bars} label={title} />}
        {note && <Text size="sm" tone="dim">{note}</Text>}
      </Stack>
    </Card>
  );
}

/** The collection itself, counted by genre, format, publication decade and year, and page count (ADR-0125). */
export function LibraryStatsPage() {
  const stats = useQuery({ queryKey: ["stats", "library"], queryFn: () => get<LibraryStats>("/stats/library") });
  const s = stats.data;
  const missing = (n: number, what: string) => (n > 0 ? `${plural(n, "title has", "titles have")} no ${what} and ${n === 1 ? "is" : "are"} left out.` : undefined);
  return (
    <Page>
      <PageHeader title="Library stats" description="The books, comics, audiobooks and paper copies in the libraries you can open. Each chart counts titles; a title with no value for a chart is left out of it. Click an entry to list its titles." />
      <NavTabs label="Stats" items={[{ to: "/stats", label: "Reading", end: true }, { to: "/stats/library", label: "Library" }]} />
      {stats.isPending ? <Busy /> : <ErrorBox error={stats.error} />}
      {s && (
        <Stack>
          <div className="lt-stat-tiles" data-testid="library-tiles">
            <Tile value={s.titles.toLocaleString()} label={s.titles === 1 ? "Title" : "Titles"} />
            <Tile value={s.genreCount.toLocaleString()} label={s.genreCount === 1 ? "Genre" : "Genres"} />
            <Tile value={s.formats.length.toLocaleString()} label={s.formats.length === 1 ? "Format" : "Formats"} />
            <Tile value={s.years.length ? `${s.years[0]!.year}-${s.years[s.years.length - 1]!.year}` : "None"} label="Publication years" />
          </div>
          <ChartCard testId="chart-genres" title="Genres" unit="Genre" kind="shelf" empty="No title has a genre yet."
            bars={s.genres.map((g) => ({ label: g.label, value: g.count, to: genreLink(g.label) }))}
            note={[s.genreCount > s.genres.length ? `The ${s.genres.length} most common of ${s.genreCount.toLocaleString()} genres.` : "", missing(s.withoutGenre, "genre")].filter(Boolean).join(" ") || undefined} />
          <ChartCard testId="chart-formats" title="Formats" unit="Format" empty="No titles yet."
            bars={s.formats.map((f) => ({ label: formatName(f.label), value: f.count, to: formatLink(f.label) }))}
            note="A title with more than one format counts under each." />
          <ChartCard testId="chart-decades" title="Publication decade" unit="Decade" empty="No title has a publication date yet."
            bars={s.decades.map((d) => ({ label: d.label, value: d.count, to: decadeLink(d.label) }))} note={missing(s.withoutPublished, "publication date")} />
          <ChartCard testId="chart-pages" title="Page count" unit="Pages" empty="No title has a page count yet."
            bars={s.pageCounts.map((p) => ({ label: p.label, value: p.count, to: pagesLink(p.label) }))} note={missing(s.withoutPageCount, "page count")} />
          <ChartCard testId="chart-years" title="Publication year timeline" unit="Year" kind="almanac" empty="No title has a publication date yet."
            bars={yearBars(s.years).map((b) => (b.value > 0 ? { ...b, to: yearLink(Number(b.label)) } : b))} note={missing(s.withoutPublished, "publication date")} />
        </Stack>
      )}
    </Page>
  );
}
