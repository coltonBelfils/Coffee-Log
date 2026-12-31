import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import { BeanFormPage } from "./BeanFormPage";

afterEach(() => {
  vi.restoreAllMocks();
});

describe("BeanFormPage", () => {
  it("supports inline roaster quick-create, origins validation, and creating a bean", async () => {
    let beanPostBody: Record<string, unknown> | null = null;
    vi.spyOn(globalThis, "fetch").mockImplementation(async (input) => {
      const req = input instanceof Request ? input : null;
      const url = new URL(
        typeof input === "string" ? input : input instanceof URL ? input.toString() : input.url,
      );
      const method = req?.method ?? "GET";

      if (url.pathname === "/api/v1/roasters" && method === "GET") {
        return new Response(JSON.stringify({ items: [], page: { next_cursor: null } }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }
      if (url.pathname === "/api/v1/roasters" && method === "POST") {
        return new Response(
          JSON.stringify({
            id: "r-new",
            name: "Dak Coffee",
            city: "Amsterdam",
            version: 1,
            created_at: "2026-02-01T00:00:00Z",
            updated_at: "2026-02-01T00:00:00Z",
          }),
          { status: 201, headers: { "Content-Type": "application/json" } },
        );
      }
      if (url.pathname === "/api/v1/beans" && method === "POST" && req) {
        beanPostBody = (await req.clone().json()) as Record<string, unknown>;
        return new Response(
          JSON.stringify({
            id: "b-new",
            roaster_id: "r-new",
            name: "Milky Cake",
            is_blend: false,
            is_decaf: false,
            status: "in_stock",
            version: 1,
            created_at: "2026-02-01T00:00:00Z",
            updated_at: "2026-02-01T00:00:00Z",
          }),
          { status: 201, headers: { "Content-Type": "application/json" } },
        );
      }
      return new Response("{}", { status: 404 });
    });

    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={qc}>
        <MemoryRouter initialEntries={["/beans/new"]}>
          <Routes>
            <Route path="/beans/new" element={<BeanFormPage mode="create" />} />
            <Route path="/beans/:beanId" element={<div>Bean detail route</div>} />
          </Routes>
        </MemoryRouter>
      </QueryClientProvider>,
    );

    fireEvent.change(screen.getByLabelText(/Bean \/ roast name/i), {
      target: { value: "Milky Cake" },
    });

    // Quick-create roaster inline without losing bean name input.
    fireEvent.click(screen.getByRole("button", { name: "+ New roaster" }));
    fireEvent.change(screen.getByLabelText("New roaster name"), { target: { value: "Dak Coffee" } });
    fireEvent.click(screen.getByRole("button", { name: "Create & select roaster" }));

    expect(await screen.findByLabelText(/Bean \/ roast name/i)).toHaveValue("Milky Cake");

    // Add origin with invalid percentage sum > 100 first to verify validation.
    fireEvent.click(screen.getByRole("button", { name: "Add origin" }));
    fireEvent.change(screen.getByLabelText(/Country/i), { target: { value: "Colombia" } });
    fireEvent.change(screen.getByLabelText(/Blend percentage/i), { target: { value: "100" } });

    fireEvent.click(screen.getByRole("button", { name: "Add origin" }));
    const countries = screen.getAllByLabelText(/Country/i);
    const pcts = screen.getAllByLabelText(/Blend percentage/i);
    fireEvent.change(countries[1]!, { target: { value: "Peru" } });
    fireEvent.change(pcts[1]!, { target: { value: "20" } });

    fireEvent.click(screen.getByRole("button", { name: "Create bean" }));
    expect(await screen.findByText(/cannot sum to more than 100%/i)).toBeInTheDocument();

    fireEvent.change(pcts[0]!, { target: { value: "80" } });
    fireEvent.click(screen.getByRole("button", { name: "Create bean" }));

    expect(await screen.findByText("Bean detail route")).toBeInTheDocument();
    expect(beanPostBody).toMatchObject({
      roaster_id: "r-new",
      name: "Milky Cake",
      origins: [
        { country: "Colombia", percentage: 80 },
        { country: "Peru", percentage: 20 },
      ],
    });
  });
});
