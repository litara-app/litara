import { expect, test } from "vitest";
import { reachedEnd } from "./endless";

const entry = (isIntersecting: boolean) => ({ isIntersecting }) as IntersectionObserverEntry;

// On a busy page the browser delivers two reports at once: the marker below the list moved out of view when rows
// arrived, then back into view when the reader scrolled on. Only the newest says where it is now; reading the first one
// ended endless scrolling until the reader scrolled away and back.
test("the newest report says whether the end of the list is in view", () => {
  expect(reachedEnd([entry(false), entry(true)])).toBe(true);
  expect(reachedEnd([entry(true), entry(false)])).toBe(false);
  expect(reachedEnd([entry(true)])).toBe(true);
  expect(reachedEnd([])).toBe(false);
});
