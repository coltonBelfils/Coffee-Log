import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { EntityRevision } from "../api/client";
import { RevisionHistoryPanel } from "./RevisionHistoryPanel";

function revision(version: number, name: string, extra: Partial<EntityRevision> = {}): EntityRevision {
  return {
    id: `rev-${version}`,
    entity_type: "roaster",
    entity_id: "r1",
    version,
    changed_by: "u1",
    changed_by_display_name: "Alex",
    change_summary: null,
    snapshot_json: { id: "r1", name, version },
    created_at: "2026-02-01T10:00:00Z",
    ...extra,
  };
}

function mockHistory(pages: Record<string, { items: EntityRevision[]; next: string | null }>) {
  const requests: string[] = [];
  vi.spyOn(globalThis, "fetch").mockImplementation(async (input) => {
    const url = new URL((input as Request).url);
    requests.push(url.pathname);
    const page = pages[url.searchParams.get("cursor") ?? ""];
    return new Response(
      JSON.stringify(
        page ? { items: page.items, page: { next_cursor: page.next } } : { title: "Broken", status: 500 },
      ),
      { status: page ? 200 : 500, headers: { "Content-Type": "application/json" } },
    );
  });
  return requests;
}

function renderPanel(isMultiUser = false) {
  render(
    <QueryClientProvider
      client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}
    >
      <RevisionHistoryPanel
        entityType="roaster"
        entityId="r1"
        currentVersion={3}
        isMultiUser={isMultiUser}
      />
    </QueryClientProvider>,
  );
  return screen.getByRole("button", { name: "Edit history" });
}

afterEach(() => {
  vi.restoreAllMocks();
});

describe("RevisionHistoryPanel", () => {
  it("fetches only when opened and shows what each edit changed", async () => {
    const requests = mockHistory({
      "": {
        items: [revision(2, "Heart Roasters", { change_summary: "Full name" }), revision(1, "Heart")],
        next: null,
      },
    });
    const toggle = renderPanel();
    expect(requests).toEqual([]);
    expect(toggle).toHaveAttribute("aria-expanded", "false");

    fireEvent.click(toggle);
    expect(await screen.findByText("Full name")).toBeInTheDocument();
    expect(requests).toEqual(["/api/v1/roasters/r1/revisions"]);
    expect(screen.getByText("Heart")).toBeInTheDocument();
    expect(screen.getByText("Heart Roasters")).toBeInTheDocument();
    expect(screen.getByText("Added to the catalog")).toBeInTheDocument();
  });

  it("names editors only when there are several members", async () => {
    mockHistory({ "": { items: [revision(1, "Heart")], next: null } });
    fireEvent.click(renderPanel(true));
    expect(await screen.findByText(/Alex/)).toBeInTheDocument();
  });

  it("does not name the editor in solo mode", async () => {
    mockHistory({ "": { items: [revision(1, "Heart")], next: null } });
    fireEvent.click(renderPanel(false));
    expect(await screen.findByText("Added to the catalog")).toBeInTheDocument();
    expect(screen.queryByText(/Alex/)).not.toBeInTheDocument();
  });

  it("never shows a revision before the one it is compared with has loaded", async () => {
    mockHistory({
      "": { items: [revision(3, "C"), revision(2, "B")], next: "older" },
      older: { items: [revision(1, "A")], next: null },
    });
    fireEvent.click(renderPanel());
    expect(await screen.findByText(/Version 3/)).toBeInTheDocument();
    expect(screen.queryByText(/Version 2/)).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Show older edits" }));
    expect(await screen.findByText(/Version 2/)).toBeInTheDocument();
    expect(screen.getByText(/Version 1/)).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Show older edits" })).not.toBeInTheDocument();
  });

  it("offers the raw snapshot for inspection", async () => {
    mockHistory({ "": { items: [revision(1, "Heart")], next: null } });
    fireEvent.click(renderPanel());
    fireEvent.click(await screen.findByText("Raw data"));
    expect(screen.getByText(/"name": "Heart"/)).toBeInTheDocument();
  });

  it("offers a retry when history cannot be loaded", async () => {
    mockHistory({});
    fireEvent.click(renderPanel());
    expect(await screen.findByRole("button", { name: "Retry" })).toBeInTheDocument();
  });
});
