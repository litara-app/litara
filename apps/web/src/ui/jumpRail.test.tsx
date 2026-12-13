import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, test } from "vitest";
import { JumpRail, letterAt } from "./JumpRail";

afterEach(cleanup);

test("an item is filed under the last letter that starts at or before it", () => {
  const starts = [{ letter: "#", offset: 0 }, { letter: "D", offset: 2 }, { letter: "M", offset: 5 }];
  expect(letterAt(starts, 0)).toBe("#");
  expect(letterAt(starts, 1)).toBe("#");
  expect(letterAt(starts, 2)).toBe("D");
  expect(letterAt(starts, 4)).toBe("D");
  expect(letterAt(starts, 99)).toBe("M");
  expect(letterAt([], 3)).toBe(null);
});

describe("the rail's marked letter", () => {
  const starts = [{ letter: "A", offset: 0 }, { letter: "R", offset: 100 }, { letter: "W", offset: 170 }];

  test("follows the list until a letter is chosen, then stays on the chosen letter", () => {
    // The end of a list cannot scroll far enough to put W at the top, so the list still reads R there.
    const jumped: number[] = [];
    render(<JumpRail label="Jump" starts={starts} current="R" onJump={(o) => jumped.push(o)} />);
    expect(screen.getByRole("button", { name: "Jump to R" }).getAttribute("aria-current")).toBe("true");
    fireEvent.click(screen.getByRole("button", { name: "Jump to W" }));
    expect(jumped).toEqual([170]);
    expect(screen.getByRole("button", { name: "Jump to W" }).getAttribute("aria-current")).toBe("true");
    expect(screen.getByRole("button", { name: "Jump to R" }).getAttribute("aria-current")).toBeNull();
  });

  test("drops a chosen letter that the list no longer has", () => {
    const { rerender } = render(<JumpRail label="Jump" starts={starts} current="A" onJump={() => {}} />);
    fireEvent.click(screen.getByRole("button", { name: "Jump to W" }));
    rerender(<JumpRail label="Jump" starts={starts.slice(0, 2)} current="A" onJump={() => {}} />);
    expect(screen.getByRole("button", { name: "Jump to A" }).getAttribute("aria-current")).toBe("true");
  });
});
