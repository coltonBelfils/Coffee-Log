import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import type { User } from "../api/client";
import { ThemeProvider } from "../state/theme";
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
