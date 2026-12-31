import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import { AppRoutes } from "../App";
import { ThemeProvider } from "../state/theme";

const originalPublicKeyCredential = window.PublicKeyCredential;
const originalCredentials = navigator.credentials;

function setWebAuthnSupported(supported: boolean) {
  if (!supported) {
    Object.defineProperty(window, "PublicKeyCredential", { configurable: true, value: undefined });
    return;
  }
  Object.defineProperty(window, "PublicKeyCredential", {
    configurable: true,
    value: function PublicKeyCredential() {},
  });
  Object.defineProperty(navigator, "credentials", {
    configurable: true,
    value: {
      create: vi.fn(),
      get: vi.fn(async () => ({
        id: "cred-1",
        rawId: new Uint8Array([1, 2]).buffer,
        type: "public-key",
        getClientExtensionResults: () => ({}),
        response: {
          clientDataJSON: new Uint8Array([3]).buffer,
          authenticatorData: new Uint8Array([4]).buffer,
          signature: new Uint8Array([5]).buffer,
        },
      })),
    },
  });
}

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
  Object.defineProperty(window, "PublicKeyCredential", {
    configurable: true,
    value: originalPublicKeyCredential,
  });
  Object.defineProperty(navigator, "credentials", {
    configurable: true,
    value: originalCredentials,
  });
  vi.restoreAllMocks();
});

describe("Auth routing", () => {
  it("renders BootstrapPage and shows skippable passkey prompt after account creation", async () => {
    setWebAuthnSupported(true);
    let bootstrapped = false;

    vi.spyOn(globalThis, "fetch").mockImplementation(async (input) => {
      const url = typeof input === "string" ? input : input instanceof URL ? input.toString() : input.url;
      if (url.endsWith("/api/v1/health")) {
        return new Response(JSON.stringify({ status: "ok", app_name: "Coffee Log", db: "ok" }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }
      if (url.endsWith("/api/v1/auth/status")) {
        return new Response(
          JSON.stringify({
            needs_bootstrap: !bootstrapped,
            invite_only: true,
            user_count: bootstrapped ? 1 : 0,
            passkeys_enabled: true,
          }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }
      if (url.endsWith("/api/v1/auth/bootstrap")) {
        bootstrapped = true;
        return new Response(
          JSON.stringify({
            user: {
              id: "u1",
              email: "owner@example.com",
              display_name: "Owner",
              role: "admin",
              created_at: "2026-01-01T00:00:00Z",
            },
          }),
          { status: 201, headers: { "Content-Type": "application/json" } },
        );
      }
      if (url.endsWith("/api/v1/auth/me")) {
        return new Response(
          JSON.stringify({
            id: "u1",
            email: "owner@example.com",
            display_name: "Owner",
            role: "admin",
            created_at: "2026-01-01T00:00:00Z",
          }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }
      if (url.includes("/api/v1/shops")) {
        return new Response(
          JSON.stringify({ items: [], page: { next_cursor: null } }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }
      return new Response(JSON.stringify({ type: "about:blank", title: "Not Found", status: 404 }), {
        status: 404,
        headers: { "Content-Type": "application/problem+json" },
      });
    });

    renderRoutes("/");
    expect(await screen.findByRole("heading", { name: "Create admin account" })).toBeInTheDocument();

    fireEvent.change(screen.getByLabelText("Display name"), { target: { value: "Owner" } });
    fireEvent.change(screen.getByLabelText("Email"), { target: { value: "owner@example.com" } });
    fireEvent.change(screen.getByLabelText("Password"), { target: { value: "strongpassword1" } });
    fireEvent.click(screen.getByRole("button", { name: "Create account" }));

    expect(await screen.findByRole("heading", { name: "Add a passkey?" })).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Skip for now" }));
    expect(await screen.findByRole("heading", { name: "Explore" })).toBeInTheDocument();
  });

  it("shows enabled passkey button when supported and signs in with passkey", async () => {
    setWebAuthnSupported(true);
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
      "/api/v1/auth/passkeys/login/begin": {
        status: 200,
        body: { challenge_id: "ch-login", options: { publicKey: { challenge: "AQID", rpId: "localhost" } } },
      },
      "/api/v1/auth/passkeys/login/finish": {
        status: 200,
        body: {
          user: {
            id: "u1",
            email: "owner@example.com",
            display_name: "Owner",
            role: "admin",
            created_at: "2026-01-01T00:00:00Z",
          },
        },
      },
      "/api/v1/shops?limit=25": {
        status: 200,
        body: { items: [], page: { next_cursor: null } },
      },
    });

    renderRoutes("/");
    expect(await screen.findByRole("heading", { name: "Sign in" })).toBeInTheDocument();
    const button = screen.getByRole("button", { name: "Sign in with passkey" });
    expect(button).toBeEnabled();

    fireEvent.click(button);
    expect(await screen.findByRole("heading", { name: "Explore" })).toBeInTheDocument();
  });

  it("hides passkey button when passkeys are disabled on the server", async () => {
    setWebAuthnSupported(true);
    mockFetch({
      "/api/v1/health": { status: 200, body: { status: "ok", app_name: "Coffee Log", db: "ok" } },
      "/api/v1/auth/status": {
        status: 200,
        body: { needs_bootstrap: false, invite_only: true, user_count: 1, passkeys_enabled: false },
      },
      "/api/v1/auth/me": {
        status: 401,
        body: { type: "about:blank", title: "Unauthorized", status: 401, detail: "authentication required" },
      },
    });

    renderRoutes("/");
    expect(await screen.findByRole("heading", { name: "Sign in" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Sign in with passkey" })).not.toBeInTheDocument();
  });

  it("hides passkey button when WebAuthn is unsupported by the browser", async () => {
    setWebAuthnSupported(false);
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
    expect(screen.queryByRole("button", { name: "Sign in with passkey" })).not.toBeInTheDocument();
  });
});
