import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, test } from "vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { AppearancePage } from "../settings/AppearancePage";
import { ThemeProvider, useTheme } from "./ThemeProvider";

beforeEach(() => { localStorage.clear(); delete document.documentElement.dataset.theme; delete document.documentElement.dataset.spine; });
afterEach(cleanup);

test("the Reading Room theme is the default", () => {
  render(<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}><ThemeProvider><AppearancePage /></ThemeProvider></QueryClientProvider>);
  expect(document.documentElement.dataset.theme).toBe("reading-room");
  expect(screen.getByRole("radio", { name: "Reading Room" }).getAttribute("aria-checked")).toBe("true");
});

test("choosing Clean applies and remembers the theme", () => {
  render(<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}><ThemeProvider><AppearancePage /></ThemeProvider></QueryClientProvider>);
  fireEvent.click(screen.getByRole("radio", { name: "Clean" }));
  expect(document.documentElement.dataset.theme).toBe("clean");
  expect(localStorage.getItem("litara.theme")).toBe("clean");
});

test("a saved choice is used on the next visit", () => {
  localStorage.setItem("litara.theme", "clean");
  render(<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}><ThemeProvider><AppearancePage /></ThemeProvider></QueryClientProvider>);
  expect(document.documentElement.dataset.theme).toBe("clean");
});

function ModeProbe() {
  const { mode, toggleMode } = useTheme();
  return <button onClick={toggleMode}>mode: {mode}</button>;
}

test("the light/dark toggle forces a mode, applies it to the page and remembers it", () => {
  localStorage.clear();
  delete document.documentElement.dataset.mode;
  render(<ThemeProvider><ModeProbe /></ThemeProvider>);
  fireEvent.click(screen.getByRole("button"));
  expect(document.documentElement.dataset.mode).toBe("dark");
  expect(localStorage.getItem("litara.mode")).toBe("dark");
  fireEvent.click(screen.getByRole("button"));
  expect(document.documentElement.dataset.mode).toBe("light");
});

test("the book spine is on every cover by default, and can be limited to drawn covers or turned off", () => {
  render(<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}><ThemeProvider><AppearancePage /></ThemeProvider></QueryClientProvider>);
  expect(document.documentElement.dataset.spine).toBe("always");
  expect(screen.getByRole("radio", { name: "Always" }).getAttribute("aria-checked")).toBe("true");
  fireEvent.click(screen.getByRole("radio", { name: "Only without a cover" }));
  expect(document.documentElement.dataset.spine).toBe("plain");
  expect(localStorage.getItem("litara.spine")).toBe("plain");
  fireEvent.click(screen.getByRole("radio", { name: "Off" }));
  expect(document.documentElement.dataset.spine).toBe("off");
});

test("a saved spine choice is used on the next visit, and the Clean theme hides the choice", () => {
  localStorage.setItem("litara.spine", "off");
  localStorage.setItem("litara.theme", "clean");
  render(<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}><ThemeProvider><AppearancePage /></ThemeProvider></QueryClientProvider>);
  expect(document.documentElement.dataset.spine).toBe("off");
  expect(screen.queryByRole("radio", { name: "Only without a cover" })).toBeNull();
});
