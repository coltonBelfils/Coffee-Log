import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import { AppRoutes } from "../App";
import { ThemeProvider } from "../state/theme";

function mockFetch(routes: Record<string, { status: number; body: unknown }>) {
  return vi.spyOn(globalThis, "fetch").mockImplementation(async (input) => {
    const url = typeof input === "string" ? input : input instanceof URL ? input.toString() : input.url;
    const match = Object.entries(routes).find(([suffix]) => url.endsWith(suffix));
    if (!match) {
      return new Response(JSON.stringify({ type: "about:blank", title: "Not Found", status: 404 }), {
        status: 404,
        headers: { "Content-Type": "application/problem+json" },
      });
    }
    const [, res] = match;
    return new Response(JSON.stringify(res.body), {
      status: res.status,
      headers: {
        "Content-Type": res.status >= 400 ? "application/problem+json" : "application/json",
      },
    });
  });
}

function renderRoutes(initialPath = "/") {
  const qc = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(
    <QueryClientProvider client={qc}>
      <ThemeProvider>
        <MemoryRouter initialEntries={[initialPath]}>
          <AppRoutes />
        </MemoryRouter>
      </ThemeProvider>
    </QueryClientProvider>,
  );
}

afterEach(() => {
  vi.restoreAllMocks();
});

describe("Auth routing", () => {
  it("renders BootstrapPage when needs_bootstrap is true", async () => {
    mockFetch({
      "/api/v1/health": { status: 200, body: { status: "ok", app_name: "Coffee Log", db: "ok" } },
      "/api/v1/auth/status": {
        status: 200,
        body: { needs_bootstrap: true, invite_only: true, user_count: 0, passkeys_enabled: true },
      },
    });

    renderRoutes("/");
    expect(await screen.findByRole("heading", { name: "Create admin account" })).toBeInTheDocument();
  });

  it("renders LoginPage when bootstrapped and unauthenticated", async () => {
    mockFetch({
      "/api/v1/health": { status: 200, body: { status: "ok", app_name: "Coffee Log", db: "ok" } },
      "/api/v1/auth/status": {
        status: 200,
        body: { needs_bootstrap: false, invite_only: true, user_count: 1, passkeys_enabled: true },
      },
      "/api/v1/auth/me": {
        status: 401,
        body: { type: "about:blank", title: "Unauthorized", status: 401, detail: "authentication required" },
      },
    });

    renderRoutes("/");
    expect(await screen.findByRole("heading", { name: "Sign in" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Passkey sign-in coming soon" })).toBeDisabled();
  });
});
