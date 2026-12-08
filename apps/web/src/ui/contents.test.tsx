import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { afterEach, expect, test, vi } from "vitest";
import { Contents, ContentsSection, useContentsSummary } from "./contents";

afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

function Count() {
  useContentsSummary("3 saved");
  return <p>three</p>;
}

test("the margin lists sections in page order with their summaries; a click marks it without the arrival ring (ADR-0141)", async () => {
  render(
    <MemoryRouter initialEntries={["/settings/email"]}>
      <Contents>
        <ContentsSection id="a" title="First" summary="On"><p>a</p></ContentsSection>
        <ContentsSection id="b" title="Second"><Count /></ContentsSection>
      </Contents>
    </MemoryRouter>,
  );
  const nav = await screen.findByRole("navigation", { name: "On this page" });
  const links = [...nav.querySelectorAll("a")];
  expect(links.map((a) => a.textContent)).toEqual(["FirstOn", "Second3 saved"]);
  expect(links[1]!.getAttribute("href")).toBe("#b");
  fireEvent.click(links[1]!);
  expect(links[1]!.getAttribute("aria-current")).toBe("location");
  expect(document.getElementById("b")!.hasAttribute("data-arrived")).toBe(false);
});

test("one section shows no margin, and a section works without one", () => {
  render(<MemoryRouter><Contents><ContentsSection id="only" title="Only"><p>x</p></ContentsSection></Contents></MemoryRouter>);
  expect(screen.queryByRole("navigation")).toBeNull();
  expect(document.getElementById("only")).toBeTruthy();
  cleanup();
  render(<ContentsSection id="bare" title="Bare"><p>y</p></ContentsSection>);
  expect(document.getElementById("bare")).toBeTruthy();
});
