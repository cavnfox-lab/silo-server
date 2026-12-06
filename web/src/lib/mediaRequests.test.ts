// @vitest-environment node

import { describe, expect, it } from "vitest";

import type { MediaRequest } from "@/api/types";
import { requestDisplayWording } from "./mediaRequests";

const wording = { label: "Searching", detail: "Looking for a release" };
const base: Pick<MediaRequest, "status" | "outcome" | "state" | "wording" | "download"> = {
  status: "queued",
  outcome: "active",
  state: "processing",
  wording,
};
const download = (phase: string): MediaRequest["download"] => ({
  phase,
  downloads: 1,
  updated_at: "2026-01-02T03:04:05.000Z",
});

describe("requestDisplayWording", () => {
  it("shows the plugin's words for a processing request", () => {
    expect(requestDisplayWording(base)).toEqual(wording);
    expect(requestDisplayWording({ ...base, status: "downloading", state: undefined })).toEqual(
      wording,
    );
  });

  it("reads exactly as before without wording or a label", () => {
    expect(requestDisplayWording({ ...base, wording: undefined })).toBeUndefined();
    expect(requestDisplayWording({ ...base, wording: { label: "", detail: "x" } })).toBeUndefined();
  });

  it("lets live download progress win while bytes move", () => {
    expect(requestDisplayWording({ ...base, download: download("downloading") })).toBeUndefined();
    expect(requestDisplayWording({ ...base, download: download("something-new") })).toBeUndefined();
    expect(requestDisplayWording({ ...base, download: download("queued") })).toEqual(wording);
    expect(requestDisplayWording({ ...base, download: download("importing") })).toEqual(wording);
  });

  it("keeps Silo's own words for every other state", () => {
    for (const state of [
      "pending",
      "approved",
      "partially_available",
      "available",
      "declined",
      "cancelled",
      "failed",
    ] as const) {
      expect(requestDisplayWording({ ...base, state })).toBeUndefined();
    }
  });
});
