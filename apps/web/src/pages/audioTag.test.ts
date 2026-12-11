import { expect, test } from "vitest";
import { audioTag } from "./TitleTile";

test("the audiobook tag names its file format", () => {
  expect(audioTag({ recordingCount: 1, audioFormats: ["m4b"] })).toBe("M4B");
  expect(audioTag({ recordingCount: 2, audioFormats: ["m4b", "mp3"] })).toBe("M4B +");
});

test("the audiobook tag says AUDIO when the format is not known, and is absent without a recording", () => {
  expect(audioTag({ recordingCount: 1, audioFormats: [] })).toBe("AUDIO");
  expect(audioTag({ recordingCount: 1 })).toBe("AUDIO");
  expect(audioTag({ recordingCount: 0, audioFormats: ["mp3"] })).toBeNull();
});
