import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { User } from "../api/client";
import { DEFAULT_PWA, PwaContext, type PwaState } from "../state/pwa";
import { ThemeProvider } from "../state/theme";
import { stubCaches } from "../test/fakeCaches";
import { AccountPage } from "./AccountPage";

const memberUser: User = {
  id: "u1",
  email: "member@example.com",
  display_name: "Member",
  role: "member",
  created_at: "2026-01-01T00:00:00Z",
};

describe("AccountPage", () => {
  it("uses dynamic appName in the Appearance description instead of hardcoded text", () => {
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={qc}>
        <ThemeProvider>
          <AccountPage user={memberUser} appName="Roastbook" />
        </ThemeProvider>
      </QueryClientProvider>,
    );

    expect(
      screen.getByText("Choose how Roastbook adapts to your screen."),
    ).toBeInTheDocument();
    expect(screen.queryByText(/Coffee Log/)).not.toBeInTheDocument();
  });
});

describe("App & offline card", () => {
  afterEach(() => vi.unstubAllGlobals());

  function show(state: Partial<PwaState>) {
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={qc}>
        <ThemeProvider>
          <PwaContext.Provider value={{ ...DEFAULT_PWA, ...state }}>
            <AccountPage user={memberUser} appName="Roastbook" />
          </PwaContext.Provider>
        </ThemeProvider>
      </QueryClientProvider>,
    );
  }

  it("says what is kept on the device and what never is", () => {
    show({ offlineSupport: "ready" });
    expect(screen.getByRole("heading", { name: "App & offline" })).toBeInTheDocument();
    expect(screen.getByText(/private notes are never kept/i)).toBeInTheDocument();
    expect(screen.getByText("Ready")).toBeInTheDocument();
  });

  it("explains why offline use isn't available without a secure connection", () => {
    show({ offlineSupport: "unsupported" });
    expect(screen.getByText("Not available")).toBeInTheDocument();
    expect(screen.getByText(/needs HTTPS/)).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Remove saved copies" })).not.toBeInTheDocument();
  });

  it("installs through the browser when it can, and gives steps when it can't", () => {
    const install = vi.fn(async () => undefined);
    show({ canInstall: true, install });
    fireEvent.click(screen.getByRole("button", { name: "Install Roastbook" }));
    expect(install).toHaveBeenCalledTimes(1);
    expect(screen.queryByText(/Add to Home Screen/)).not.toBeInTheDocument();
  });

  it("does not offer installing from inside the installed app", () => {
    show({ installed: true, canInstall: true });
    expect(screen.getByText("Installed")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /^Install/ })).not.toBeInTheDocument();
  });

  it("removes saved copies on request and confirms it", async () => {
    const cached = stubCaches(["coffeelog-offline-reads", "workbox-precache-v2"]);
    show({ offlineSupport: "ready" });
    fireEvent.click(screen.getByRole("button", { name: "Remove saved copies" }));
    expect(await screen.findByText("Saved copies removed from this device.")).toBeInTheDocument();
    expect(cached.names()).toEqual(["workbox-precache-v2"]);
  });
});
