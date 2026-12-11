import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { CoverProgress, progressCaption } from "./progress";

afterEach(cleanup);

// ADR-0176: one foil line per bar, labelled with how far; nothing without progress.
test("the cover shows one line per bar, labelled", () => {
  render(<CoverProgress progress={{ bars: [{ medium: "ebook", fraction: 0.62 }, { medium: "audio", fraction: 0.41 }], ebook: 0.62, audio: 0.41, paper: null }} />);
  const bar = screen.getByTestId("cover-progress");
  expect(bar.getAttribute("aria-label")).toBe("62% read · 41% listened");
  const lines = bar.querySelectorAll(".lt-cover-progress-line");
  expect(lines).toHaveLength(2);
  expect((lines[1]!.firstChild as HTMLElement).style.getPropertyValue("--lt-done")).toBe("41%");
});

test("no progress, no line", () => {
  const { container } = render(<CoverProgress progress={null} />);
  expect(container.innerHTML).toBe("");
});

test("the title page caption names the other place when there is one", () => {
  expect(progressCaption({ bars: [{ medium: "ebook", fraction: 0.62 }], ebook: 0.62, audio: 0.41, paper: null })).toBe("62% · ebook (audiobook 41%)");
  expect(progressCaption({ bars: [{ medium: "audio", fraction: 0.7 }], ebook: null, audio: 0.7, paper: null })).toBe("70% · audiobook");
  expect(progressCaption({ bars: [{ medium: "ebook", fraction: 0.2 }, { medium: "audio", fraction: 0.5 }], ebook: 0.2, audio: 0.5, paper: null })).toBe("ebook 20% · audiobook 50%");
});
