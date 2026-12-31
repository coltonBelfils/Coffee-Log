import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { UserNote } from "../api/client";
import { PrivateNotePanel } from "./PrivateNotePanel";

function renderPanel(existingNote: UserNote | null) {
  const qc = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  });
  return render(
    <QueryClientProvider client={qc}>
      <PrivateNotePanel
        targetType="shop"
        targetId="shop-1"
        existingNote={existingNote}
      />
    </QueryClientProvider>,
  );
}

afterEach(() => {
  vi.restoreAllMocks();
});

describe("PrivateNotePanel", () => {
  it("labels Layer 3 privacy clearly and saves a new note", async () => {
    let putBody: Record<string, unknown> | null = null;
    vi.spyOn(globalThis, "fetch").mockImplementation(async (input, init) => {
      if (input instanceof Request) {
        putBody = (await input.clone().json()) as Record<string, unknown>;
      } else if (typeof init?.body === "string") {
        putBody = JSON.parse(init.body) as Record<string, unknown>;
      }
      return new Response(
        JSON.stringify({
          id: "n1",
          target_type: "shop",
          target_id: "shop-1",
          body: "Ask for Ethiopian pour-over",
          version: 1,
          created_at: "2026-02-01T12:00:00Z",
          updated_at: "2026-02-01T12:00:00Z",
        }),
        { status: 200, headers: { "Content-Type": "application/json" } },
      );
    });

    renderPanel(null);

    expect(screen.getByRole("heading", { name: "My Private Note" })).toBeInTheDocument();
    expect(screen.getByText(/never shared, aggregated, or searchable/i)).toBeInTheDocument();

    fireEvent.change(screen.getByRole("textbox", { name: "My Private Note" }), {
      target: { value: "Ask for Ethiopian pour-over" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Save private note" }));

    expect(await screen.findByText("Private note saved.")).toBeInTheDocument();
    expect(putBody).toEqual({ body: "Ask for Ethiopian pour-over", version: null });
  });

  it("preserves draft text on 409 conflict and lets user overwrite latest", async () => {
    const versionsSent: Array<number | null | undefined> = [];
    vi.spyOn(globalThis, "fetch").mockImplementation(async (input) => {
      const req = input instanceof Request ? input : null;
      const method = req?.method ?? "GET";
      if (method === "PUT" && req) {
        const parsed = (await req.clone().json()) as { body: string; version?: number | null };
        versionsSent.push(parsed.version);
        if (parsed.version === 1) {
          return new Response(
            JSON.stringify({
              type: "about:blank",
              title: "Conflict",
              status: 409,
              detail: "note version conflict",
            }),
            { status: 409, headers: { "Content-Type": "application/problem+json" } },
          );
        }
        return new Response(
          JSON.stringify({
            id: "n1",
            target_type: "shop",
            target_id: "shop-1",
            body: parsed.body,
            version: 3,
            created_at: "2026-02-01T12:00:00Z",
            updated_at: "2026-02-01T13:00:00Z",
          }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }
      return new Response(
        JSON.stringify({
          id: "n1",
          target_type: "shop",
          target_id: "shop-1",
          body: "Updated elsewhere",
          version: 2,
          created_at: "2026-02-01T12:00:00Z",
          updated_at: "2026-02-01T12:30:00Z",
        }),
        { status: 200, headers: { "Content-Type": "application/json" } },
      );
    });

    renderPanel({
      id: "n1",
      target_type: "shop",
      target_id: "shop-1",
      body: "Original text",
      version: 1,
      created_at: "2026-02-01T12:00:00Z",
      updated_at: "2026-02-01T12:00:00Z",
    });

    const textarea = screen.getByRole("textbox", { name: "My Private Note" });
    fireEvent.change(textarea, { target: { value: "My local draft" } });
    fireEvent.click(screen.getByRole("button", { name: "Update private note" }));

    expect(await screen.findByText(/Your draft is preserved below/)).toBeInTheDocument();
    expect(screen.getByText(/Updated elsewhere/)).toBeInTheDocument();
    expect(textarea).toHaveValue("My local draft");

    fireEvent.click(screen.getByRole("button", { name: "Save my text over latest" }));
    await waitFor(() => expect(screen.getByText("Private note saved.")).toBeInTheDocument());
    expect(versionsSent).toEqual([1, 2]);
  });

  describe("when the page is a saved offline copy", () => {
    const note: UserNote = {
      id: "n1",
      target_type: "shop",
      target_id: "shop-1",
      body: "Window seat",
      version: 1,
      created_at: "2026-02-01T12:00:00Z",
      updated_at: "2026-02-01T12:00:00Z",
    };
    const qc = new QueryClient();
    const panel = (existingNote: UserNote | null, withheld: boolean) => (
      <QueryClientProvider client={qc}>
        <PrivateNotePanel targetType="shop" targetId="shop-1" existingNote={existingNote} withheld={withheld} />
      </QueryClientProvider>
    );

    it("says the note isn't kept here instead of showing an empty note to overwrite", () => {
      const view = render(panel(null, true));
      expect(screen.getByText(/isn't kept on this device/)).toBeInTheDocument();
      expect(screen.queryByRole("textbox")).not.toBeInTheDocument();

      view.rerender(panel(note, false));
      expect(screen.getByRole("textbox")).toHaveValue("Window seat");
    });

    it("keeps an unsaved draft when the connection drops and comes back", () => {
      const view = render(panel(note, false));
      fireEvent.change(screen.getByRole("textbox"), { target: { value: "My draft" } });
      view.rerender(panel(null, true));
      expect(screen.getByRole("textbox")).toHaveValue("My draft");
      view.rerender(panel(note, false));
      expect(screen.getByRole("textbox")).toHaveValue("My draft");
    });
  });
});
