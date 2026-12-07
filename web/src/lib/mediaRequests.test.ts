// @vitest-environment node

import { describe, expect, it } from "vitest";

import type { MediaRequest } from "@/api/types";
import { ownRequestHref, requestDisplayWording, requestShowsDownloadPhase } from "./mediaRequests";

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

describe("requestShowsDownloadPhase", () => {
  it("hides the phase line while the plugin's label shows", () => {
    expect(requestShowsDownloadPhase({ ...base, download: download("queued") })).toBe(false);
    expect(requestShowsDownloadPhase(base)).toBe(false);
  });

  it("keeps it when live progress wins", () => {
    expect(requestShowsDownloadPhase({ ...base, download: download("downloading") })).toBe(true);
  });

  it("keeps it with no wording", () => {
    expect(
      requestShowsDownloadPhase({ ...base, wording: undefined, download: download("queued") }),
    ).toBe(true);
  });
});

describe("requestDisplayWording for the viewer's request state", () => {
  const state = { status: "queued" as const, state: "processing" as const, wording };

  it("gives the label and detail while the request processes, with no outcome", () => {
    expect(requestDisplayWording(state)).toEqual(wording);
  });

  it("leaves the generic label when bytes move or there is no wording", () => {
    expect(requestDisplayWording({ ...state, download: download("downloading") })).toBeUndefined();
    expect(requestDisplayWording({ ...state, wording: undefined })).toBeUndefined();
    expect(
      requestDisplayWording({ ...state, state: "pending", status: "pending" }),
    ).toBeUndefined();
  });
});

describe("ownRequestHref", () => {
  it("opens the yours tab, at one request when its id is known", () => {
    expect(ownRequestHref()).toBe("/requests?tab=yours");
    expect(ownRequestHref("a b")).toBe("/requests?tab=yours&request=a%20b");
  });
});
