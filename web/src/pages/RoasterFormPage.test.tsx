import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import { RoasterFormPage } from "./RoasterFormPage";

afterEach(() => {
  vi.restoreAllMocks();
});

describe("RoasterFormPage", () => {
  it("preserves draft on 409 conflict and allows retrying over latest version", async () => {
    const versions: number[] = [];
    vi.spyOn(globalThis, "fetch").mockImplementation(async (input) => {
      const req = input instanceof Request ? input : null;
      const method = req?.method ?? "GET";
      if (method === "GET") {
        return new Response(
          JSON.stringify({
            roaster: {
              id: "r1",
              name: versions.length > 0 ? "Sey Updated" : "Sey",
              city: "Brooklyn",
              version: versions.length > 0 ? 2 : 1,
              created_at: "2026-02-01T00:00:00Z",
              updated_at: "2026-02-01T00:00:00Z",
            },
            my_note: null,
            photos: [],
          }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }
      if (method === "PATCH" && req) {
        const body = (await req.clone().json()) as { version: number; name: string };
        versions.push(body.version);
        if (body.version === 1) {
          return new Response(
            JSON.stringify({ type: "about:blank", title: "Conflict", status: 409, detail: "conflict" }),
            { status: 409, headers: { "Content-Type": "application/problem+json" } },
          );
        }
        return new Response(
          JSON.stringify({
            id: "r1",
            name: body.name,
            version: 3,
            created_at: "2026-02-01T00:00:00Z",
            updated_at: "2026-02-01T00:00:00Z",
          }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }
      return new Response("{}", { status: 404 });
    });

    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={qc}>
        <MemoryRouter initialEntries={["/roasters/r1/edit"]}>
          <Routes>
            <Route path="/roasters/:roasterId/edit" element={<RoasterFormPage mode="edit" />} />
            <Route path="/roasters/:roasterId" element={<div>Roaster detail route</div>} />
          </Routes>
        </MemoryRouter>
      </QueryClientProvider>,
    );

    const nameInput = await screen.findByLabelText(/Roaster name/i);
    fireEvent.change(nameInput, { target: { value: "Sey Coffee Brooklyn" } });
    fireEvent.click(screen.getByRole("button", { name: "Save changes" }));

    expect(await screen.findByText(/Your draft is preserved/)).toBeInTheDocument();
    expect(nameInput).toHaveValue("Sey Coffee Brooklyn");

    fireEvent.click(screen.getByRole("button", { name: "Retry saving my edits" }));
    expect(await screen.findByText("Roaster detail route")).toBeInTheDocument();
    expect(versions).toEqual([1, 2]);
  });
});
