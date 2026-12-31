import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Invite } from "../api/client";
import { InviteManager } from "./InviteManager";

function invite(id: string, overrides: Partial<Invite> = {}): Invite {
  return {
    id,
    label: id,
    max_uses: 1,
    used_count: 0,
    expires_at: "2999-01-01T00:00:00Z",
    revoked_at: null,
    created_at: "2026-01-01T00:00:00Z",
    ...overrides,
  };
}

let invites: Invite[];
let created: Record<string, unknown> | null;
const writeText = vi.fn<(text: string) => Promise<void>>();

beforeEach(() => {
  invites = [];
  created = null;
  writeText.mockReset().mockResolvedValue(undefined);
  Object.defineProperty(navigator, "clipboard", { configurable: true, value: { writeText } });
  vi.spyOn(globalThis, "fetch").mockImplementation(async (input) => {
    const request = input as Request;
    const path = new URL(request.url).pathname;
    const reply = (body: unknown, status = 200) =>
      new Response(JSON.stringify(body), {
        status,
        headers: { "Content-Type": "application/json" },
      });
    if (path === "/api/v1/auth/invites" && request.method === "GET") {
      return reply({ items: invites });
    }
    if (path === "/api/v1/auth/invites" && request.method === "POST") {
      created = (await request.json()) as Record<string, unknown>;
      const next = invite("new", { label: "Sam" });
      invites = [next, ...invites];
      return reply({ invite: next, code: "ABC+123" }, 201);
    }
    if (request.method === "DELETE") {
      invites = invites.map((inv) =>
        path.endsWith(`/${inv.id}`) ? { ...inv, revoked_at: "2026-02-01T00:00:00Z" } : inv,
      );
      return new Response(null, { status: 204 });
    }
    return reply({}, 404);
  });
});

afterEach(() => {
  vi.restoreAllMocks();
});

function renderManager() {
  render(
    <QueryClientProvider
      client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}
    >
      <InviteManager />
    </QueryClientProvider>,
  );
}

describe("InviteManager", () => {
  it("creates an invite with a chosen expiry and shares it as a link or a code", async () => {
    renderManager();
    fireEvent.change(screen.getByLabelText("Label (optional)"), { target: { value: " Sam " } });
    fireEvent.change(screen.getByLabelText("Expires after (days)"), { target: { value: "3" } });
    fireEvent.click(screen.getByRole("button", { name: "Create invite" }));

    fireEvent.click(await screen.findByRole("button", { name: "Copy link" }));
    expect(created).toEqual({ label: "Sam", max_uses: 1, expires_in_hours: 72 });
    expect(writeText).toHaveBeenLastCalledWith(
      `${window.location.origin}/register?invite=ABC%2B123`,
    );
    expect(await screen.findByRole("button", { name: "Link copied" })).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Copy code" }));
    expect(writeText).toHaveBeenLastCalledWith("ABC+123");
  });

  it("says so when the browser refuses to copy", async () => {
    writeText.mockRejectedValue(new Error("denied"));
    renderManager();
    fireEvent.click(screen.getByRole("button", { name: "Create invite" }));
    fireEvent.click(await screen.findByRole("button", { name: "Copy code" }));
    expect(await screen.findByRole("alert")).toHaveTextContent(/copy it by hand/);
  });

  it("separates usable invites from past ones and says why each one ended", async () => {
    invites = [
      invite("open"),
      invite("used", { used_count: 1 }),
      invite("late", { expires_at: "2020-01-01T00:00:00Z" }),
      invite("pulled", { revoked_at: "2026-01-02T00:00:00Z" }),
    ];
    renderManager();
    expect(await screen.findByText("open")).toBeInTheDocument();
    expect(screen.getByText("Active")).toBeInTheDocument();
    expect(screen.queryByText("late")).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Past (3)" }));
    expect(screen.queryByText("open")).not.toBeInTheDocument();
    expect(within(screen.getByText("used").closest("li")!).getByText("Used")).toBeInTheDocument();
    expect(within(screen.getByText("late").closest("li")!).getByText("Expired")).toBeInTheDocument();
    expect(within(screen.getByText("pulled").closest("li")!).getByText("Revoked")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /^Revoke/ })).not.toBeInTheDocument();
  });

  it("revokes only after confirmation", async () => {
    invites = [invite("open")];
    renderManager();
    fireEvent.click(await screen.findByRole("button", { name: "Revoke open" }));
    expect(invites[0]?.revoked_at).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Confirm revoke" }));

    await waitFor(() => expect(invites[0]?.revoked_at).not.toBeNull());
    expect(await screen.findByText("Invite revoked. Its code no longer works.")).toBeInTheDocument();
    await waitFor(() => expect(screen.queryByText("open")).not.toBeInTheDocument());
  });

  it("stops offering a new code once that invite is revoked", async () => {
    renderManager();
    fireEvent.click(screen.getByRole("button", { name: "Create invite" }));
    expect(await screen.findByText("ABC+123")).toBeInTheDocument();

    fireEvent.click(await screen.findByRole("button", { name: "Revoke Sam" }));
    fireEvent.click(screen.getByRole("button", { name: "Confirm revoke" }));
    await waitFor(() => expect(screen.queryByText("ABC+123")).not.toBeInTheDocument());
  });
});
