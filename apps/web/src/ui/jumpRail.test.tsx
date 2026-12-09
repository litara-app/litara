import { expect, test } from "vitest";
import { letterAt } from "./JumpRail";

test("an item is filed under the last letter that starts at or before it", () => {
  const starts = [{ letter: "#", offset: 0 }, { letter: "D", offset: 2 }, { letter: "M", offset: 5 }];
  expect(letterAt(starts, 0)).toBe("#");
  expect(letterAt(starts, 1)).toBe("#");
  expect(letterAt(starts, 2)).toBe("D");
  expect(letterAt(starts, 4)).toBe("D");
  expect(letterAt(starts, 99)).toBe("M");
  expect(letterAt([], 3)).toBe(null);
});
