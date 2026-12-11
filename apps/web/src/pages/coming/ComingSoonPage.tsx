import { useState } from "react";
import {
  icons, Busy, Button, EmptyState, ErrorBox, Heading, Page, PageHeader, Panel, releaseWords, SegmentedField, SourceTag, Stack, Text, TextLink, Toolbar,
} from "../../ui";
import { authorPath, seriesPath } from "../directories/directory";
import {
  daysUntil, distanceWords, groupReleases, isFollowing, monthsAhead, nextRelease, providerOf, releaseCover, today, useComingSoon, useFollows, useSetFollow,
  type Follow, type FollowKind, type ReleaseGroup, type ReleaseItem, type ReleaseScope,
} from "./follows";

/*
 * Coming soon (ADR-0150 point 7): new and announced books of what the reader follows.
 * Look (ADR-0175): the next book to arrive with a day countdown, then a timeline by month with a Today mark.
 */

const SCOPES = [
  { value: "followed", label: "Following", icon: icons.bell },
  { value: "all", label: "Every author", icon: icons.user },
];

/** Follow or stop following an author or series, on its page. */
export function FollowButton({ kind, name }: { kind: FollowKind; name: string }) {
  const follows = useFollows();
  const set = useSetFollow();
  const on = isFollowing(follows.data, kind, name);
  const what = kind === "author" ? "this author" : "this series";
  return (
    <Button block variant={on ? "subtle" : undefined} icon={on ? icons.check : icons.bell} loading={set.isPending} disabled={!follows.data}
      title={on ? `New books by ${what} appear in Coming soon. Click to stop.` : `Show new and coming books of ${what} in Coming soon`}
      data-testid="follow" aria-pressed={on} onClick={() => set.mutate({ kind, name, follow: !on })}>
      {on ? "Following" : "Follow"}
    </Button>
  );
}

function place(it: ReleaseItem) {
  const bits: React.ReactNode[] = [];
  if (it.seriesName && it.seriesNumber > 0) bits.push(<span key="s">Book {it.seriesNumber} of <TextLink to={seriesPath(it.seriesName)}>{it.seriesName}</TextLink></span>);
  else if (it.seriesName) bits.push(<span key="s"><TextLink to={seriesPath(it.seriesName)}>{it.seriesName}</TextLink></span>);
  if (it.authors[0]) bits.push(<span key="a">{bits.length > 0 && " · "}<TextLink to={authorPath(it.authors[0])}>{it.authors[0]}</TextLink></span>);
  return bits.length ? <>{bits}</> : undefined;
}

function Following({ items }: { items: Follow[] }) {
  const set = useSetFollow();
  const row = (f: Follow) => (
    <li key={`${f.kind}-${f.name}`} data-testid="follow-row" data-following={f.following}>
      <TextLink to={f.kind === "author" ? authorPath(f.name) : seriesPath(f.name)}>{f.name}</TextLink>
      <i aria-hidden="true" />
      <span>
        {f.source === "started" ? "From your reading" : "Followed by you"}{" "}
        <Button size="sm" variant="subtle" icon={f.following ? icons.close : icons.bell} onClick={() => set.mutate({ kind: f.kind, name: f.name, follow: !f.following })}>
          {f.following ? "Unfollow" : "Follow again"}
        </Button>
      </span>
    </li>
  );
  const authors = items.filter((f) => f.kind === "author");
  const series = items.filter((f) => f.kind === "series");
  return (
    <Panel title="What you follow">
      <Stack gap="sm">
        <Text size="sm" tone="dim">You follow the authors and series of books you start or finish. Use Follow on any author or series page to add one.</Text>
        {authors.length > 0 && <><Heading level={3}>Authors</Heading><ul className="lt-contents">{authors.map(row)}</ul></>}
        {series.length > 0 && <><Heading level={3}>Series</Heading><ul className="lt-contents">{series.map(row)}</ul></>}
      </Stack>
    </Panel>
  );
}

/** A release's cover in full colour, or its title and author on a plain board when there is none. */
function ReleaseCover({ it }: { it: ReleaseItem }) {
  const src = releaseCover(it.coverPath);
  return (
    <span className="lt-release-cover" data-blank={src ? undefined : true}>
      {src ? <img src={src} alt="" loading="lazy" /> : <span aria-hidden="true"><b>{it.title}</b><small>{it.authors[0]}</small></span>}
    </span>
  );
}

function credit(it: ReleaseItem) {
  const provider = providerOf(it.url);
  return provider ? <SourceTag provider={provider} url={it.url} /> : null;
}

/** "Out 13 Oct", "Coming 12 Jan", "Coming in 2027" or "Date not announced". */
function dayWords(it: ReleaseItem) {
  if (!it.released) return "Date not announced";
  if (it.released.length === 4) return `Coming in ${it.released}`;
  return `${it.state === "new" ? "Out" : "Coming"} ${releaseWords(it.released, false)}`;
}

function NextUp({ it, items, now }: { it: ReleaseItem; items: ReleaseItem[]; now: string }) {
  const days = daysUntil(it.released, now);
  const months = monthsAhead(items, now);
  const most = Math.max(1, ...months.map((m) => m.count));
  const coming = items.filter((i) => i.state === "coming");
  // A year alone comes after that year's months, and undated books last, as on the timeline.
  const rank = (d: string) => (!d ? "9" : d.length === 4 ? `${d}-13` : d);
  const then = coming.filter((i) => i.key !== it.key).sort((a, b) => rank(a.released).localeCompare(rank(b.released)))[0];
  return (
    <div className="lt-card lt-release-hero" data-framed data-testid="next-release">
      <ReleaseCover it={it} />
      <div className="lt-release-hero-main">
        <span className="lt-release-kicker">Next to arrive</span>
        <Heading level={2}>{it.title}</Heading>
        {place(it) && <div className="lt-release-place">{place(it)}</div>}
        <div className="lt-release-count">
          {days !== null && days > 0 ? <><b>{days}</b><span>{days === 1 ? "day" : "days"} to go · {releaseWords(it.released)}</span></>
            : <span>{days === 0 ? "Out today" : dayWords(it)}{it.released.length > 4 && days !== 0 ? ` ${it.released.slice(0, 4)}` : ""}</span>}
        </div>
        {credit(it)}
      </div>
      <div className="lt-release-ahead">
        <span className="lt-release-kicker">The months ahead</span>
        <ol aria-label="Books announced in the months ahead">
          {months.map((m) => (
            <li key={m.key} data-now={m.now || undefined} title={`${m.count} ${m.count === 1 ? "book" : "books"}`}>
              <i style={{ "--lt-bar": `${Math.round((m.count / most) * 100)}%` } as React.CSSProperties} />{m.label}
            </li>
          ))}
        </ol>
        <Text size="sm" tone="dim">
          {coming.length} announced{then ? <> · then <b>{then.title}</b>{then.released.length === 10 ? `, ${releaseWords(then.released, false)}` : ""}</> : ""}
        </Text>
      </div>
    </div>
  );
}

function ReleaseCard({ it, now, showFollowed }: { it: ReleaseItem; now: string; showFollowed: boolean }) {
  const far = distanceWords(it.released, now);
  return (
    <div className="lt-card lt-release" data-framed data-pad="sm" data-testid="release" data-state={it.state}>
      <ReleaseCover it={it} />
      <div>
        <h3 className="lt-release-title" title={it.title}>{it.title}</h3>
        {place(it) && <div className="lt-release-place">{place(it)}</div>}
        <div className="lt-release-when">
          <b>{dayWords(it)}</b>{far && it.released.length === 10 && <span>· {far}</span>}
          {credit(it)}
          {showFollowed && it.followed && <span className="lt-release-followed" title="From an author or series you follow">{icons.bell}Following</span>}
        </div>
      </div>
    </div>
  );
}

function Timeline({ groups, now, showFollowed }: { groups: ReleaseGroup[]; now: string; showFollowed: boolean }) {
  const firstAhead = groups.findIndex((g) => !g.out);
  return (
    <div className="lt-release-line">
      {groups.map((g, i) => (
        <div key={g.key} className="lt-release-stop">
          {i === firstAhead && i > 0 && <div className="lt-release-today" aria-label="Today"><span>Today</span></div>}
          <section className="lt-release-month" data-testid="release-group" aria-label={g.label} data-out={g.out || undefined}>
            <div className="lt-release-node" aria-hidden="true"><b>{g.mark}</b><small>{g.sub}</small></div>
            <div className="lt-release-cards">
              {g.items.map((it) => <ReleaseCard key={it.key} it={it} now={now} showFollowed={showFollowed} />)}
            </div>
          </section>
        </div>
      ))}
    </div>
  );
}

export function ComingSoonPage() {
  const [scope, setScope] = useState<ReleaseScope>("followed");
  const list = useComingSoon(scope);
  const follows = useFollows();
  const items = list.data?.items ?? [];
  const groups = groupReleases(items);
  const next = nextRelease(items);
  const now = today();
  const followsNone = scope === "followed" && list.data?.following === 0;
  return (
    <Page>
      <PageHeader title="Coming soon" description="New and announced books you don't have yet, from the authors and series you follow." />
      <Toolbar aria-label="Coming soon options">
        <SegmentedField label="Show books of" items={SCOPES} value={scope} onValue={(v) => setScope(v === "all" ? "all" : "followed")} />
      </Toolbar>
      <ErrorBox error={list.error ?? follows.error} />
      {list.isPending ? <Busy /> : (
        <div className="lt-stack lt-coming" data-gap="md">
          {groups.length === 0 && (
            <EmptyState title={followsNone ? "You don't follow anyone yet" : "Nothing new or announced"}>
              {followsNone
                ? "Start a book, or use Follow on an author or series page. Their new books will appear here."
                : "Release dates come from Hardcover and are checked about once a week. Matched series are checked on their own schedule."}
            </EmptyState>
          )}
          {next && <NextUp it={next} items={items} now={now} />}
          {groups.length > 0 && <Timeline groups={groups} now={now} showFollowed={scope === "all"} />}
          {follows.data && follows.data.items.length > 0 && <Following items={follows.data.items} />}
        </div>
      )}
    </Page>
  );
}
