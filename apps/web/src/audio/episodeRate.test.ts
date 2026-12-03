import { afterEach, expect, test } from "vitest";
import { savedRate } from "./EpisodePlayer";

afterEach(() => localStorage.clear());

test("each podcast keeps its own speed, and one never changed follows the default", () => {
  expect(savedRate("a")).toBe(1);
  localStorage.setItem("litara.podcastRate", "1.5");
  expect(savedRate("a")).toBe(1.5);
  localStorage.setItem("litara.podcastRate.a", "2");
  expect(savedRate("a")).toBe(2);
  expect(savedRate("b")).toBe(1.5);
  localStorage.setItem("litara.podcastRate.b", "7"); // not a speed the player offers
  expect(savedRate("b")).toBe(1.5);
});
