import { useState } from "react";
import {
  icons, Busy, Button, EmptyState, ErrorBox, Heading, MissingMemberTile, OrderGrid, Page, PageHeader, Panel, SegmentedField, Stack, Text, TextLink, Toolbar,
} from "../../ui";
import { authorPath, seriesPath } from "../directories/directory";
import {
  groupReleases, isFollowing, providerOf, releaseCover, useComingSoon, useFollows, useSetFollow, type Follow, type FollowKind, type ReleaseItem, type ReleaseScope,
} from "./follows";

/* Coming soon (ADR-0150 point 7): new and announced books of what the reader follows, by month. */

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

export function ComingSoonPage() {
  const [scope, setScope] = useState<ReleaseScope>("followed");
  const list = useComingSoon(scope);
  const follows = useFollows();
  const groups = groupReleases(list.data?.items ?? []);
  const followsNone = scope === "followed" && list.data?.following === 0;
  return (
    <Page>
      <PageHeader title="Coming soon" description="New and announced books you don't have yet, from the authors and series you follow." />
      <Toolbar aria-label="Coming soon options">
        <SegmentedField label="Show books of" items={SCOPES} value={scope} onValue={(v) => setScope(v === "all" ? "all" : "followed")} />
      </Toolbar>
      <ErrorBox error={list.error ?? follows.error} />
      {list.isPending ? <Busy /> : (
        <Stack>
          {groups.length === 0 && (
            <EmptyState title={followsNone ? "You don't follow anyone yet" : "Nothing new or announced"}>
              {followsNone
                ? "Start a book, or use Follow on an author or series page. Their new books will appear here."
                : "Release dates come from Hardcover and are checked about once a week. Matched series are checked on their own schedule."}
            </EmptyState>
          )}
          {groups.map((g) => (
            <section key={g.key} className="lt-release-month" data-testid="release-group" aria-label={g.label}>
              <Heading level={2} serif>{g.label}</Heading>
              <OrderGrid>
                {g.items.map((it) => (
                  <MissingMemberTile key={it.key} title={it.title} author={it.authors[0]} released={it.released} state={it.state}
                    cover={releaseCover(it.coverPath)} url={it.url} provider={providerOf(it.url)} place={place(it)} />
                ))}
              </OrderGrid>
            </section>
          ))}
          {follows.data && follows.data.items.length > 0 && <Following items={follows.data.items} />}
        </Stack>
      )}
    </Page>
  );
}
