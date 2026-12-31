import { QueryClientProvider } from "@tanstack/react-query";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiProblemError, UnreachableError, type User } from "../api/client";
import { AppRoutes } from "../App";
import { stubCaches } from "../test/fakeCaches";
import { reportServerReachable } from "./connection";
import { rememberSession } from "./offlineData";
import { PwaProvider, usePwa } from "./pwa";
import { createAppQueryClient } from "./queryClient";
import { registerServiceWorker } from "./swRegister";
import { ThemeProvider } from "./theme";

vi.mock("./swRegister", () => ({ registerServiceWorker: vi.fn(() => vi.fn()) }));

const ada: User = {
  id: "u1",
  email: "ada@example.com",
  display_name: "Ada",
  role: "member",
  created_at: "2026-01-01T00:00:00Z",
};
const status = { needs_bootstrap: false, invite_only: true, user_count: 1, passkeys_enabled: false };
const RUNTIME = ["coffeelog-offline-reads", "coffeelog-offline-photos", "coffeelog-offline-map"];

function setNavigatorOnline(online: boolean) {
  vi.spyOn(navigator, "onLine", "get").mockReturnValue(online);
  window.dispatchEvent(new Event(online ? "online" : "offline"));
}

type Route = (request: Request) => unknown;
function serve(routes: Record<string, Route | { status: number; body: unknown }>) {
  return vi.spyOn(globalThis, "fetch").mockImplementation(async (input) => {
    const request = input as Request;
    const path = new URL(request.url).pathname.replace("/api/v1", "");
    const hit = routes[`${request.method} ${path}`];
    if (!hit) {
      return Response.json({ items: [], next_cursor: null });
    }
    if (typeof hit === "function") {
      return Response.json(hit(request));
    }
    return new Response(hit.status === 204 ? null : JSON.stringify(hit.body), {
      status: hit.status,
      headers: { "Content-Type": hit.status >= 400 ? "application/problem+json" : "application/json" },
    });
  });
}

function wrap(children: ReactNode, qc = createAppQueryClient(), path = "/account") {
  render(
    <QueryClientProvider client={qc}>
      <ThemeProvider>
        <PwaProvider>
          <MemoryRouter initialEntries={[path]}>{children}</MemoryRouter>
        </PwaProvider>
      </ThemeProvider>
    </QueryClientProvider>,
  );
  return qc;
}

beforeEach(() => {
  window.localStorage.clear();
  vi.mocked(registerServiceWorker).mockClear();
  setNavigatorOnline(true);
  reportServerReachable(true);
});
afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

describe("starting without a connection", () => {
  it("opens the app for the last signed-in person", async () => {
    rememberSession({ user: ada, status });
    vi.spyOn(globalThis, "fetch").mockRejectedValue(new TypeError("Failed to fetch"));
    wrap(<AppRoutes />);
    expect(await screen.findByRole("heading", { name: "Account" })).toBeInTheDocument();
    expect(screen.getByText("ada@example.com")).toBeInTheDocument();
  });

  it("does not open for anyone when nobody was signed in", async () => {
    vi.spyOn(globalThis, "fetch").mockRejectedValue(new TypeError("Failed to fetch"));
    wrap(<AppRoutes />);
    expect(await screen.findByText(/Can't reach the server\. Check your connection/)).toBeInTheDocument();
    expect(screen.queryByText(/saved copy/)).not.toBeInTheDocument();

    serve({
      "GET /auth/status": () => status,
      "GET /auth/me": { status: 401, body: { title: "Unauthorized", status: 401 } },
    });
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    expect(await screen.findByLabelText(/password/i)).toBeInTheDocument();
  });
});

describe("ending a session", () => {
  const signedIn = {
    "GET /auth/status": () => status,
    "GET /auth/me": () => ada,
    "GET /auth/passkeys": () => ({ items: [] }),
    "GET /health": () => ({ status: "ok", app_name: "Coffee Log", db: "ok" }),
  };

  it("signing out clears memory, saved copies and the remembered person, but keeps the app itself", async () => {
    const cached = stubCaches([...RUNTIME, "workbox-precache-v2"]);
    serve({ ...signedIn, "POST /auth/logout": { status: 204, body: null } });
    const qc = wrap(<AppRoutes />);
    await screen.findByRole("heading", { name: "Account" });
    qc.setQueryData(["shops", "s1"], { my_note: "SECRET" });
    expect(JSON.stringify(window.localStorage)).toContain("ada@example.com");

    fireEvent.click(screen.getByRole("button", { name: "Sign out" }));

    expect(await screen.findByRole("button", { name: /sign in/i })).toBeInTheDocument();
    expect(cached.names()).toEqual(["workbox-precache-v2"]);
    expect(qc.getQueryData(["shops", "s1"])).toBeUndefined();
    expect(JSON.stringify(window.localStorage)).not.toContain("ada@example.com");
  });

  it("keeps you signed in and says so when signing out can't reach the server", async () => {
    const cached = stubCaches(RUNTIME);
    const fetchSpy = serve(signedIn);
    wrap(<AppRoutes />);
    await screen.findByRole("heading", { name: "Account" });
    fetchSpy.mockRejectedValue(new TypeError("Failed to fetch"));

    fireEvent.click(screen.getByRole("button", { name: "Sign out" }));

    expect(await screen.findByText(/still signed in/i)).toBeInTheDocument();
    expect(cached.names()).toHaveLength(3);
  });

  it("clears saved copies when the server says the session has expired", async () => {
    const cached = stubCaches(RUNTIME);
    rememberSession({ user: ada, status });
    serve({ ...signedIn, "GET /auth/me": { status: 401, body: { title: "Unauthorized", status: 401 } } });
    wrap(<AppRoutes />);
    expect(await screen.findByRole("button", { name: /sign in/i })).toBeInTheDocument();
    await waitFor(() => expect(cached.names()).toEqual([]));
    expect(JSON.stringify(window.localStorage)).not.toContain("ada@example.com");
  });

  it("signing in starts from nothing, whoever used the device before", async () => {
    serve({
      ...signedIn,
      "GET /auth/me": { status: 401, body: { title: "Unauthorized", status: 401 } },
      "POST /auth/login": () => ({ user: ada }),
    });
    const qc = wrap(<AppRoutes />, undefined, "/login");
    const email = await screen.findByLabelText(/email/i);
    const cached = stubCaches(RUNTIME);
    qc.setQueryData(["shops", "s1"], { my_note: "SECRET" });
    fireEvent.change(email, { target: { value: "ada@example.com" } });
    fireEvent.change(screen.getByLabelText(/password/i), { target: { value: "correct horse battery" } });
    fireEvent.submit(email.closest("form")!);
    await waitFor(() => expect(qc.getQueryData(["auth", "me"])).toEqual(ada));
    expect(cached.names()).toEqual([]);
    expect(qc.getQueryData(["shops", "s1"])).toBeUndefined();
  });
});

describe("PwaProvider", () => {
  function Probe() {
    const pwa = usePwa();
    return (
      <div>
        <p>{pwa.connection}</p>
        <p>{pwa.updateReady ? "update ready" : "up to date"}</p>
        <button onClick={pwa.applyUpdate}>apply</button>
        <button onClick={pwa.dismissUpdate}>later</button>
        {pwa.canInstall ? <button onClick={() => void pwa.install()}>install</button> : null}
      </div>
    );
  }

  it("refreshes everything on screen once the server answers again", async () => {
    const fetchSpy = vi.spyOn(globalThis, "fetch").mockRejectedValue(new TypeError("Failed to fetch"));
    const qc = createAppQueryClient();
    const invalidate = vi.spyOn(qc, "invalidateQueries");
    wrap(<Probe />, qc);
    act(() => setNavigatorOnline(false));
    expect(screen.getByText("offline")).toBeInTheDocument();
    expect(invalidate).not.toHaveBeenCalled();

    fetchSpy.mockImplementation(async () => Response.json({ status: "ok", app_name: "x", db: "ok" }));
    act(() => setNavigatorOnline(true));
    expect(await screen.findByText("online")).toBeInTheDocument();
    await waitFor(() => expect(invalidate).toHaveBeenCalledTimes(1));
  });

  it("waits for the person before switching to a new version", () => {
    const apply = vi.fn();
    vi.mocked(registerServiceWorker).mockReturnValue(apply);
    wrap(<Probe />);
    const callbacks = vi.mocked(registerServiceWorker).mock.calls[0]![0];
    act(() => callbacks.onUpdateReady());
    expect(screen.getByText("update ready")).toBeInTheDocument();
    expect(apply).not.toHaveBeenCalled();

    fireEvent.click(screen.getByText("apply"));
    expect(apply).toHaveBeenCalledTimes(1);
    fireEvent.click(screen.getByText("later"));
    expect(screen.getByText("up to date")).toBeInTheDocument();
  });

  it("offers installing only after the browser says it can, and only once", async () => {
    wrap(<Probe />);
    expect(screen.queryByText("install")).not.toBeInTheDocument();
    const prompt = vi.fn(async () => undefined);
    const event = Object.assign(new Event("beforeinstallprompt", { cancelable: true }), {
      prompt,
      userChoice: Promise.resolve({ outcome: "accepted" }),
    });
    act(() => void window.dispatchEvent(event));
    fireEvent.click(screen.getByText("install"));
    await waitFor(() => expect(screen.queryByText("install")).not.toBeInTheDocument());
    expect(prompt).toHaveBeenCalledTimes(1);
  });
});

describe("query defaults", () => {
  const options = createAppQueryClient().getDefaultOptions();
  const retry = options.queries!.retry as (count: number, error: Error) => boolean;

  it("asks for data while offline so saved copies can answer, and never parks a change", () => {
    expect(options.queries!.networkMode).toBe("always");
    expect(options.queries!.refetchOnReconnect).toBe(true);
    expect(options.mutations!.networkMode).toBe("always");
  });

  it("retries only failures that retrying could fix", () => {
    const problem = (s: number) => new ApiProblemError({ type: "about:blank", title: "x", status: s }, s);
    expect(retry(0, new UnreachableError("GET"))).toBe(false);
    expect(retry(0, problem(404))).toBe(false);
    expect(retry(0, problem(500))).toBe(true);
    expect(retry(2, problem(500))).toBe(false);
  });
});

