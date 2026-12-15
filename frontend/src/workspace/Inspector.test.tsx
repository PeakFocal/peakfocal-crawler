// SPDX-License-Identifier: Apache-2.0

import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import type { PageDetails } from "../api/types";
import { DetailsTab } from "./Inspector";

function details(values: Record<string, string | null>): { state: "ready"; value: PageDetails } {
  return { state: "ready", value: { url: "https://site.test/a", values } as PageDetails };
}

describe("redirect target on the Details tab", () => {
  it("names where a redirect leads, with the status and title of the target", () => {
    render(
      <DetailsTab
        d={details({
          status_code: "302",
          redirect_count: "1",
          final_url: "https://site.test/a/",
          redirect_target_status: "200",
          redirect_target_title: "Page A",
        })}
      />,
    );
    expect(screen.getByText("Redirects to")).toBeTruthy();
    expect(screen.getByText("https://site.test/a/")).toBeTruthy();
    expect(screen.getByText("200")).toBeTruthy();
    expect(screen.getByText(/Page A/)).toBeTruthy();
  });

  it("says so when the target was not fetched, and shows no title for an external target", () => {
    const { unmount } = render(
      <DetailsTab d={details({ status_code: "302", redirect_count: "1", final_url: "https://far.test/x" })} />,
    );
    expect(screen.getByText("Target not fetched in this crawl")).toBeTruthy();
    unmount();
    render(
      <DetailsTab
        d={details({
          status_code: "302",
          redirect_count: "1",
          final_url: "https://far.test/x",
          redirect_target_status: "200",
        })}
      />,
    );
    expect(screen.queryByText(/no title/)).toBeNull();
    expect(screen.getByText("200")).toBeTruthy();
  });

  it("shows no redirect row for a URL that does not redirect", () => {
    render(<DetailsTab d={details({ status_code: "200", redirect_count: "0", final_url: "https://site.test/a" })} />);
    expect(screen.queryByText("Redirects to")).toBeNull();
  });
});
