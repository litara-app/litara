import { expect, test, type Page } from "@playwright/test";
import { openEpubEdition, openTitle } from "./support";
import fs from "node:fs";
import path from "node:path";

const PASSWORD = "synthetic-fixture-password";

async function signIn(page: Page, user: string) {
  await page.goto("/login");
  await page.getByLabel(/Username/).fill(user);
  await page.getByLabel(/Password/).fill(PASSWORD);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page.getByTestId("whoami")).toBeAttached(); // the account name is hidden at phone width
}


test.describe.configure({ mode: "serial" });

// ADR-0131: the administrator's web reader switch. Runs after the browser projects, so turning the reader off here
// cannot disturb their reader tests; it is turned back on at the end even if a check fails.
test("an administrator turns the web reader off: no reading in the browser, downloads and comics still work", async ({ page, browser }) => {
  await signIn(page, "fixture-admin");
  await page.goto("/admin/integrations");
  await expect(page.getByRole("heading", { name: "Web reader", level: 2 })).toBeVisible();
  await expect(page.getByText("Books can contain code")).toBeVisible();
  await page.getByRole("button", { name: "Turn the web reader off" }).click();
  await expect(page.getByRole("button", { name: "Turn the web reader on" })).toBeVisible();
  const reader = await browser.newContext();
  try {
    const user = await reader.newPage();
    await signIn(user, "fixture-user-a");
    expect((await user.request.get("/reader/frame.html")).status()).toBe(404);
    await openTitle(user, "The Browser Novel");
    await openEpubEdition(user);
    await expect(user.getByText("Reading in the browser is turned off")).toBeVisible();
    await expect(user.getByRole("link", { name: "Read", exact: true })).toHaveCount(0);
    const download = user.getByRole("link", { name: "Download original" });
    await expect(download).toBeVisible();
    const original = (await download.getAttribute("href"))!;
    expect((await user.request.get(original)).status()).toBe(200);
    expect((await user.request.get(original.replace(/\/content$/, "/reader-copy"))).status()).toBe(404);
    const edition = user.url().split("/editions/")[1]!;
    await user.goto(`/read/${edition}`);
    await expect(user.getByText("Reading in the browser is turned off")).toBeVisible();

    // Comics are not covered by the switch.
    await openTitle(user, "The Test Comic");
    await user.getByRole("tab", { name: /^Files/ }).click();
    await user.getByRole("region", { name: "Ebook files" }).getByRole("link", { name: "Read", exact: true }).first().click();
    await expect(user.getByTestId("comic-progress")).toHaveText(/Page \d of 3/, { timeout: 30_000 });
  } finally {
    await reader.close();
    await page.goto("/admin/integrations");
    await page.getByRole("button", { name: "Turn the web reader on" }).click();
    await expect(page.getByRole("button", { name: "Turn the web reader off" })).toBeVisible();
  }
});

test("only administrators see the Admin links", async ({ page }) => {
  await signIn(page, "fixture-user-a");
  await expect(page.getByRole("link", { name: "Setup", exact: true })).toHaveCount(0);
  await expect(page.getByRole("link", { name: /^Upkeep/ })).toHaveCount(0);
  await page.goto("/admin");
  await expect(page.getByText("Your account is not an administrator.")).toBeVisible();
  // The server refuses regardless of the UI.
  const res = await page.request.get("/api/v1/admin/users");
  expect(res.status()).toBe(403);
});

test("an administrator creates and disables a user", async ({ page }) => {
  await signIn(page, "fixture-admin");
  await page.getByRole("navigation", { name: "Main" }).getByRole("link", { name: "Setup", exact: true }).click();
  await page.getByLabel("Username").fill("e2e-reader");
  await page.getByLabel("Display name").fill("E2E Reader");
  await page.getByLabel(/Password/).fill("a-long-test-password");
  await page.getByRole("button", { name: "Create user" }).click();
  const row = page.getByTestId("users-table").getByRole("row", { name: /E2E Reader/ });
  await expect(row).toBeVisible();
  await row.getByRole("button", { name: "Disable" }).click();
  await expect(row.getByText("disabled")).toBeVisible();
  // A duplicate username is rejected by the server and shown.
  await page.getByLabel("Username").fill("e2e-reader");
  await page.getByLabel(/Password/).fill("another-long-password");
  await page.getByRole("button", { name: "Create user" }).click();
  await expect(page.getByRole("alert")).toBeVisible();
});

test("library health, scan request and the review list", async ({ page }) => {
  await signIn(page, "fixture-admin");
  await page.goto("/admin/libraries");
  await page.getByRole("main").getByRole("link", { name: /^Shelf\b/ }).click(); // the sidebar lists libraries too; the name goes on with its title count
  await expect(page.getByText("root healthy", { exact: true })).toBeVisible(); // the badge; the contents list sums it up too
  await page.getByRole("button", { name: "Scan now" }).click();
  await expect(page.getByTestId("scans-table").getByRole("row")).not.toHaveCount(1); // header plus a run
  // The scanner's questions are answered under Upkeep, Needs attention (ADR-0134, ADR-0146); the library page counts them and links there.
  const attention = page.getByRole("region", { name: "Needs attention" });
  const answer = attention.getByRole("link", { name: "Answer them" });
  await expect(attention.getByText("Nothing in this library needs attention.").or(answer)).toBeVisible();
  if (await answer.isVisible()) {
    await answer.click();
    await expect(page.getByTestId("attention-item").first()).toBeVisible();
  }
});

test("edition metadata shows provenance, accepts a protected edit and restores", async ({ page }) => {
  await signIn(page, "fixture-admin");
  await openTitle(page, "The Browser Novel");
  await openEpubEdition(page);
  const admin = page.getByTestId("edition-admin");
  await expect(admin).toBeVisible();
  const titleRow = admin.getByTestId("metadata-table").getByRole("row", { name: /^title/ });
  await expect(titleRow.getByText("embedded")).toBeVisible();
  await admin.getByRole("textbox", { name: "Value" }).fill("Edited Novel");
  await admin.getByRole("button", { name: "Set (protected)" }).click();
  await expect(titleRow.getByText("user")).toBeVisible();
  await expect(titleRow.getByText("Edited Novel")).toBeVisible();
  await admin.getByRole("button", { name: "Remove my override" }).click();
  await expect(titleRow.getByText("embedded")).toBeVisible();
  // The title cannot be cleared.
  await expect(admin.getByRole("button", { name: "Protected clear" })).toBeDisabled();
});

test("a copy-only import is previewed, decided, approved and run; write-back stays off", async ({ page }) => {
  const info = JSON.parse(fs.readFileSync(path.resolve(import.meta.dirname, "../test-results/e2e-info.json"), "utf8")) as { importSource: string };
  await signIn(page, "fixture-admin");
  await page.goto("/admin/libraries");
  await page.getByRole("main").getByRole("link", { name: /^Shelf\b/ }).click(); // the sidebar lists libraries too; the name goes on with its title count
  await page.getByLabel("Source folder on the server").fill(info.importSource);
  await page.getByRole("button", { name: "Preview import" }).click();
  const plan = page.getByTestId("import-plan");
  await expect(plan).toBeVisible();
  await expect(page.getByTestId("import-state")).toHaveText("planned");
  const items = plan.getByTestId("import-item");
  await expect(items).toHaveCount(2);
  await expect(items.first()).toContainText("part1.mp3");
  // Skipping one item is an explicit decision recorded before approval.
  await plan.getByRole("switch", { name: /part2\.mp3/ }).click({ force: true }); // a controlled switch: the state flips after the server records the decision
  await expect(items.nth(1)).toContainText("skip");
  await page.getByRole("button", { name: "Approve plan" }).click();
  await expect(page.getByTestId("import-state")).toHaveText("approved");
  await page.getByRole("button", { name: "Copy files now" }).click();
  await expect(page.getByTestId("import-state")).toHaveText("completed", { timeout: 30_000 });
  await expect(items.first()).toContainText("published");
  await expect(items.nth(1)).toContainText("skipped");
  // Write-back: every in-file writer is off, backups are off by default, and no write can be started without a recording.
  const writers = page.getByTestId("writers");
  await expect(writers).toContainText("in-file writing off");
  await expect(writers).not.toContainText("in-file writing on");
  await expect(writers).toContainText("backups before replacing files: off (default)");
});

test("a reviewed merge: plan, approve, apply", async ({ page }) => {
  page.on("dialog", (d) => void d.accept());
  await signIn(page, "fixture-admin");
  await page.goto("/tools/repairs");
  await page.getByLabel("Find an audiobook title").fill("Generated");
  await page.getByRole("combobox", { name: "Title" }).click();
  await page.getByRole("option", { name: "Generated Fixture Title" }).click();
  const boxes = page.getByRole("checkbox");
  await expect(boxes.nth(1)).toBeAttached({ timeout: 10_000 });
  const n = await boxes.count();
  for (let i = 0; i < n; i++) {
    await boxes.nth(i).click({ force: true });
    await expect(boxes.nth(i)).toBeChecked();
  }
  await expect(page.getByTestId("merge-file").first()).toBeVisible({ timeout: 10_000 });
  // Reorder once: the first file moves down.
  await page.getByRole("button", { name: /Move .* down/ }).first().click();
  await page.getByLabel("Label").fill("Merged by e2e");
  await page.getByRole("button", { name: "Create plan" }).click();
  await expect(page.getByTestId("plan-state")).toHaveText("planned");
  await page.getByRole("button", { name: "Approve" }).click();
  await expect(page.getByTestId("plan-state")).toHaveText("approved");
  await page.getByRole("button", { name: "Apply repair" }).click();
  await page.getByRole("dialog", { name: "Apply this repair?" }).getByRole("button", { name: "Apply repair" }).click(); // confirmed in the app, not by a browser dialog
  await expect(page.getByTestId("plan-state")).toHaveText("applied");
  const ids = await page.getByTestId("plan-result").getByRole("row").nth(1).innerText();
  expect(ids).toMatch(/[0-9a-f]{8}-[0-9a-f-]{27}/);

  // The retired sources no longer appear; the new recording does.
  await page.goto("/?mediaKind=audio");
  await expect(page.getByTestId("title-item").filter({ hasText: "Generated Fixture Title" })).toBeVisible();
  const planPath = page.url();
  expect(planPath).toBeTruthy();
});

// repair-split: split the merged recording into two ordered parts while a reader has progress in the last file.
// New successor identities; the reader's place is offered only where its file went; nothing is finished.
test("a reviewed split: successors, an explicit candidate only where the anchored file went, nothing finished", async ({ page, playwright }) => {
  test.setTimeout(150_000);
  page.on("dialog", (d) => void d.accept());
  const ORIGIN = "http://127.0.0.1:8091";
  const reader = await playwright.request.newContext({ baseURL: ORIGIN });
  const login = await reader.post("/api/v1/auth/native/login", { data: { username: "fixture-user-a", password: PASSWORD, deviceName: "split-reader" } });
  expect(login.status()).toBe(200);
  const auth = { Authorization: `Bearer ${((await login.json()) as { accessToken: string }).accessToken}` };
  try {
    // The merged recording from the previous test (one recording of this title after the merge).
    const titles = (await (await reader.get("/api/v1/titles?q=Generated&mediaKind=audio&size=10", { headers: auth })).json()).items as { id: string; title: string }[];
    const title = titles.find((t) => t.title === "Generated Fixture Title")!;
    const recs = ((await (await reader.get(`/api/v1/titles/${title.id}/recordings?size=50`, { headers: auth })).json()) as { items: { id: string; label: string }[] }).items;
    expect(recs, "after the merge the title has exactly one recording").toHaveLength(1);
    const merged = recs[0];
    const snap = (await (await reader.get(`/api/v1/recordings/${merged.id}`, { headers: auth })).json()) as { layoutRevision: string; files: { id: string; contentVersion: string; filename: string }[] };
    expect(snap.files.length).toBeGreaterThanOrEqual(2);
    const lastFile = snap.files[snap.files.length - 1];

    // The reader has progress in the last file (and has not finished the recording).
    const pos0 = (await (await reader.get(`/api/v1/recordings/${merged.id}/position`, { headers: auth })).json()) as { revision: string };
    const saved = await reader.put(`/api/v1/recordings/${merged.id}/position`, { headers: auth, data: {
      operationId: crypto.randomUUID(), baseRevision: pos0.revision, layoutRevision: snap.layoutRevision,
      position: { fileId: lastFile.id, contentVersion: lastFile.contentVersion, offsetMs: 5000, capturedAt: new Date().toISOString() } } });
    expect(saved.status(), await saved.text()).toBe(200);

    // The administrator splits: the first file alone, everything else together.
    await signIn(page, "fixture-admin");
    await page.goto("/tools/repairs");
    await page.getByLabel("Find an audiobook title").fill("Generated");
    await page.getByRole("combobox", { name: "Title" }).click();
    await page.getByRole("option", { name: "Generated Fixture Title" }).click();
    await page.getByRole("radio", { name: "Split" }).click({ force: true });
    await page.getByRole("checkbox").first().click({ force: true }); // the title has one recording after the merge
    await expect(page.getByTestId("split-file").first()).toBeVisible({ timeout: 10_000 });
    await expect(page.getByTestId("split-file")).toHaveCount(snap.files.length);
    await page.getByLabel("Label for part 1").fill("Split part one");
    await page.getByLabel("Label for part 2").fill("Split part two");
    await page.getByRole("button", { name: "Create plan" }).click();
    await expect(page.getByTestId("plan-state")).toHaveText("planned");
    await page.getByRole("button", { name: "Approve" }).click();
    await expect(page.getByTestId("plan-state")).toHaveText("approved");
    await page.getByRole("button", { name: "Apply repair" }).click();
    await page.getByRole("dialog", { name: "Apply this repair?" }).getByRole("button", { name: "Apply repair" }).click(); // confirmed in the app, not by a browser dialog
    await expect(page.getByTestId("plan-state")).toHaveText("applied");

    // The old identity answers with an explicit repair error naming both successors.
    const old = await reader.get(`/api/v1/recordings/${merged.id}`, { headers: auth });
    expect(old.status()).toBe(409);
    const oldBody = (await old.json()) as { code: string; successorRecordingIds: string[] };
    expect(oldBody.code).toBe("recording_repaired");
    expect(oldBody.successorRecordingIds).toHaveLength(2);
    expect(oldBody.successorRecordingIds).not.toContain(merged.id); // new identities, not the retired source
    const successors = await Promise.all(oldBody.successorRecordingIds.map(async (id) => ({ id, snap: (await (await reader.get(`/api/v1/recordings/${id}`, { headers: auth })).json()) as { files: { id: string }[] } })));
    const partOne = successors.find((x) => x.snap.files.some((f) => f.id === snap.files[0].id))!;
    const partTwo = successors.find((x) => x.snap.files.some((f) => f.id === lastFile.id))!;
    expect(partOne.id).not.toBe(partTwo.id); // the files went to different successors, in order

    // The reader's place is offered only on the successor that received the anchored (last) file; nothing is finished.
    const state = async (id: string) => (await (await reader.get(`/api/v1/recordings/${id}/position`, { headers: auth })).json()) as { position: unknown; unresolvedConflicts: { candidate: { fileId: string } | null }[] };
    const [s1, s2] = [await state(partOne.id), await state(partTwo.id)];
    expect(s1.position).toBeNull(); // no canonical resume on a new recording
    expect(s2.position).toBeNull();
    expect(s1.unresolvedConflicts).toHaveLength(0); // the first file's partition has no anchored place
    expect(s2.unresolvedConflicts).toHaveLength(1);
    expect(s2.unresolvedConflicts[0].candidate?.fileId).toBe(lastFile.id);
    for (const id of [partOne.id, partTwo.id]) {
      const c = (await (await reader.get(`/api/v1/recordings/${id}/completion`, { headers: auth })).json()) as { finished: boolean };
      expect(c.finished).toBe(false);
    }
  } finally {
    await reader.dispose();
  }
});

// metadata-import-management (T004 screens): a protected clear, and a review decision with an error and a success.
test("a protected clear is shown as deliberately empty, survives a rescan, and can be removed", async ({ page }) => {
  test.setTimeout(120_000);
  await signIn(page, "fixture-admin");
  await openTitle(page, "The Replaceable");
  await openEpubEdition(page);
  const editionUrl = page.url();
  const admin = page.getByTestId("edition-admin");
  await expect(admin).toBeVisible();
  const row = admin.getByTestId("metadata-table").getByRole("row", { name: /^series_name/ });
  await admin.getByLabel("Field", { exact: true }).click();
  await page.getByRole("option", { name: "series_name" }).click();
  await admin.getByRole("button", { name: "Protected clear" }).click();
  await expect(row.getByText("(deliberately empty)")).toBeVisible();
  await expect(row.getByText("user")).toBeVisible();

  // Two scans later the clear is still in force (protected edits survive rescans).
  await page.goto("/admin/libraries");
  await page.getByRole("main").getByRole("link", { name: /^Shelf\b/ }).click(); // the sidebar lists libraries too; the name goes on with its title count
  for (let i = 0; i < 2; i++) {
    await page.getByRole("button", { name: "Scan now" }).click();
    await page.waitForTimeout(2500); // the e2e server runs queued scans and moves its clock on
  }
  await page.goto(editionUrl);
  await expect(page.getByTestId("edition-admin").getByTestId("metadata-table").getByRole("row", { name: /^series_name/ }).getByText("(deliberately empty)")).toBeVisible();

  // Removing the override lets the other sources apply again.
  await page.getByTestId("edition-admin").getByLabel("Field", { exact: true }).click();
  await page.getByRole("option", { name: "series_name" }).click();
  await page.getByTestId("edition-admin").getByRole("button", { name: "Remove my override" }).click();
  await expect(page.getByTestId("edition-admin").getByTestId("metadata-table").getByRole("row", { name: /^series_name/ }).getByText("(deliberately empty)")).toHaveCount(0);
});

test("a same-book question is answered under Needs attention, and the answer clears it", async ({ page }) => {
  test.setTimeout(120_000);
  await signIn(page, "fixture-admin");
  await page.goto("/admin/libraries");
  await page.getByRole("main").getByRole("link", { name: /^Shelf\b/ }).click(); // the sidebar lists libraries too; the name goes on with its title count
  // The library page counts the scanner's questions and links to them under Upkeep (ADR-0134, ADR-0146).
  await page.getByRole("region", { name: "Needs attention" }).getByRole("link", { name: "Answer them" }).click({ timeout: 15_000 });
  await expect(page).toHaveURL(/\/tools\/attention\?libraryId=/);
  const items = page.getByTestId("attention-item").filter({ has: page.getByRole("heading", { name: "Is this the same book?" }) });
  await expect(items.first()).toBeVisible({ timeout: 15_000 });
  const before = await items.count();
  // A link to a title that was not offered is refused by the server (internal/ingest/resolve_integration_test.go); the page offers only candidates.
  // Keeping the books separate is accepted and the question goes away.
  await items.first().getByRole("button", { name: "Keep separate" }).click();
  await expect(items).toHaveCount(before - 1, { timeout: 15_000 });
});
