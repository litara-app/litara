import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { ClampedText } from "./clampedText";

afterEach(() => { cleanup(); vi.restoreAllMocks(); });

/** jsdom does no layout, so each test says how tall the text is and how much of it the clamp shows. */
function heights(scroll: number, client: number) {
  vi.spyOn(HTMLElement.prototype, "scrollHeight", "get").mockReturnValue(scroll);
  vi.spyOn(HTMLElement.prototype, "clientHeight", "get").mockReturnValue(client);
}

test("long text that fits within its lines gets no toggle", () => {
  heights(110, 110);
  render(<ClampedText text={"word ".repeat(200)} lines={6} data-testid="t" />);
  expect(screen.getByTestId("t").hasAttribute("data-clamp")).toBe(true);
  expect(screen.queryByRole("button")).toBeNull();
});

test("text that is cut gets Show more, which removes the clamp, and Show less puts it back", () => {
  heights(300, 132);
  render(<ClampedText text="Short words, narrow column." lines={6} data-testid="t" />);
  const text = screen.getByTestId("t");
  fireEvent.click(screen.getByRole("button", { name: "Show more" }));
  expect(text.hasAttribute("data-clamp")).toBe(false);
  expect(screen.getByRole("button", { name: "Show less" }).getAttribute("aria-expanded")).toBe("true");
  fireEvent.click(screen.getByRole("button", { name: "Show less" }));
  expect(text.hasAttribute("data-clamp")).toBe(true);
});
