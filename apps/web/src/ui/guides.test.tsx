import { render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { describe, expect, it } from "vitest";
import { DOCS_HOME, GuideLinksOn, guideFor } from "./guides";
import { PageHeader } from "./layout";

describe("guide links (ADR-0158)", () => {
  it("finds each page's guide, ignoring the query", () => {
    expect(guideFor("/stats")).toEqual({ name: "Reading stats", url: `${DOCS_HOME}guides/reading-stats` });
    expect(guideFor("/stats/library")?.name).toBe("Library stats");
    expect(guideFor("/authors/Ursula%20K.%20Le%20Guin")?.name).toBe("Authors");
    expect(guideFor("/admin")?.name).toBe("Users");
    expect(guideFor("/admin/book-drop")?.name).toBe("Book drop");
    expect(guideFor("/tools/repairs/abc")?.url).toBe(`${DOCS_HOME}guides/upkeep/repairs`);
  });

  it("has no guide for a page it does not know", () => {
    expect(guideFor("/titles/123")).toBeUndefined();
    expect(guideFor("/nowhere")).toBeUndefined();
  });

  it("shows the mark beside the title only while the switch is on", () => {
    const page = (on: boolean) => (
      <MemoryRouter initialEntries={["/shelves"]}>
        <GuideLinksOn.Provider value={on}><PageHeader title="Shelves" /></GuideLinksOn.Provider>
      </MemoryRouter>
    );
    const { rerender } = render(page(true));
    const mark = screen.getByTestId("guide-mark");
    expect(mark.getAttribute("href")).toBe(`${DOCS_HOME}guides/shelves`);
    expect(mark.getAttribute("target")).toBe("_blank");
    expect(mark.getAttribute("aria-label")).toContain("Guide: Shelves");
    rerender(page(false));
    expect(screen.queryByTestId("guide-mark")).toBeNull();
  });

  it("renders a header without a router or the shell, with no mark", () => {
    render(<PageHeader title="Alone" />);
    expect(screen.getByRole("heading", { name: "Alone" })).toBeTruthy();
    expect(screen.queryByTestId("guide-mark")).toBeNull();
  });
});
