// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";
import { count, displayUrl, elapsed, fieldLabel, indexability, kb, statusTone, when } from "./format";

describe("format", () => {
  it("groups counts and marks unknown ones", () => {
    expect(count(18412)).toBe("18,412");
    expect(count(-1)).toBe("–");
    expect(count(null)).toBe("–");
  });
  it("shows sizes and times", () => {
    expect(kb(49_357)).toBe("48.2");
    expect(elapsed(446_000)).toBe("07:26");
    expect(elapsed(3_723_000)).toBe("1:02:03");
  });
  it("shows on-origin URLs as paths", () => {
    expect(displayUrl("https://a.test/x?y=1", "https://a.test")).toBe("/x?y=1");
    expect(displayUrl("https://b.test/x", "https://a.test")).toBe("https://b.test/x");
    expect(displayUrl("not a url", "https://a.test")).toBe("not a url");
  });
  it("colours status classes", () => {
    expect(statusTone(200)).toBe("ok");
    expect(statusTone(301)).toBe("info");
    expect(statusTone(404)).toBe("error");
    expect(statusTone(null)).toBe("muted");
  });
  it("labels indexability and fields", () => {
    expect(indexability("noindex", "false")).toBe("Noindex");
    expect(indexability(null, "true")).toBe("Indexable");
    expect(indexability("new_reason", "false")).toBe("new_reason");
    expect(fieldLabel("status_code")).toBe("Status");
    expect(fieldLabel("rendered_word_count")).toBe("Rendered word count");
    expect(fieldLabel("redirect_target_status")).toBe("Target status");
  });
  it("says today for today's dates", () => {
    const now = new Date("2026-11-22T12:00:00");
    expect(when("2026-11-22T09:40:00", now)).toMatch(/^Today, /);
    expect(when("2026-11-17T09:40:00Z", now)).toBe("17 Nov 2026");
    expect(when("garbage", now)).toBe("");
  });
});
