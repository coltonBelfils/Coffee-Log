import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { PasskeyManager } from "./PasskeyManager";

const originalPublicKeyCredential = window.PublicKeyCredential;
const originalCredentials = navigator.credentials;

function enableWebAuthnMock() {
  Object.defineProperty(window, "PublicKeyCredential", {
    configurable: true,
    value: function PublicKeyCredential() {},
  });
  Object.defineProperty(navigator, "credentials", {
    configurable: true,
    value: {
      create: vi.fn(async () => ({
        id: "cred-new",
        rawId: new Uint8Array([1, 2, 3]).buffer,
        type: "public-key",
        getClientExtensionResults: () => ({}),
        response: {
          clientDataJSON: new Uint8Array([4]).buffer,
          attestationObject: new Uint8Array([5]).buffer,
        },
      })),
      get: vi.fn(),
    },
  });
}

function renderManager(passkeysEnabled: boolean) {
  const qc = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(
    <QueryClientProvider client={qc}>
      <PasskeyManager passkeysEnabled={passkeysEnabled} />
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

describe("PasskeyManager", () => {
  it("shows disabled notice when passkeys are disabled on the server", () => {
    renderManager(false);
    expect(screen.getByText("Passkeys are not enabled on this server.")).toBeInTheDocument();
  });

  it("lists, adds, renames, and handles 409 delete errors", async () => {
    enableWebAuthnMock();

    let items = [
      {
        id: "cred-1",
        nickname: "MacBook Pro",
        clone_warning: true,
        created_at: "2026-01-01T00:00:00Z",
        last_used_at: null,
      },
    ];
    let rejectDelete = true;

    vi.spyOn(globalThis, "fetch").mockImplementation(async (input, init) => {
      const req = input instanceof Request ? input : new Request(input, init);
      const url = new URL(req.url);
      if (url.pathname === "/api/v1/auth/passkeys" && req.method === "GET") {
        return new Response(JSON.stringify({ items }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }
      if (url.pathname === "/api/v1/auth/passkeys/register/begin" && req.method === "POST") {
        return new Response(
          JSON.stringify({
            challenge_id: "ch-1",
            options: {
              publicKey: {
                challenge: "AQID",
                user: { id: "BAUG", name: "a@example.com", displayName: "A" },
                rp: { name: "Coffee Log", id: "localhost" },
                pubKeyCredParams: [{ type: "public-key", alg: -7 }],
              },
            },
          }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }
      if (url.pathname === "/api/v1/auth/passkeys/register/finish" && req.method === "POST") {
        const body = (await req.json()) as { nickname?: string };
        const created = {
          id: "cred-2",
          nickname: body.nickname || "Passkey",
          clone_warning: false,
          created_at: "2026-01-02T00:00:00Z",
          last_used_at: null,
        };
        items = [...items, created];
        return new Response(JSON.stringify(created), {
          status: 201,
          headers: { "Content-Type": "application/json" },
        });
      }
      if (url.pathname === "/api/v1/auth/passkeys/cred-1" && req.method === "PATCH") {
        const body = (await req.json()) as { nickname: string };
        items = items.map((item) =>
          item.id === "cred-1" ? { ...item, nickname: body.nickname } : item,
        );
        return new Response(JSON.stringify(items.find((i) => i.id === "cred-1")), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }
      if (url.pathname === "/api/v1/auth/passkeys/cred-1" && req.method === "DELETE") {
        if (rejectDelete) {
          return new Response(
            JSON.stringify({
              type: "about:blank",
              title: "Conflict",
              status: 409,
              detail: "cannot delete your last sign-in method",
            }),
            { status: 409, headers: { "Content-Type": "application/problem+json" } },
          );
        }
        items = items.filter((item) => item.id !== "cred-1");
        return new Response(null, { status: 204 });
      }
      return new Response(JSON.stringify({ status: 404, title: "Not Found", type: "about:blank" }), {
        status: 404,
        headers: { "Content-Type": "application/problem+json" },
      });
    });

    renderManager(true);

    expect(await screen.findByText("MacBook Pro")).toBeInTheDocument();
    expect(screen.getByText(/Possible cloned authenticator detected/)).toBeInTheDocument();

    // Delete refusal (409)
    fireEvent.click(screen.getByRole("button", { name: "Remove" }));
    expect(
      await screen.findByText("cannot delete your last sign-in method"),
    ).toBeInTheDocument();

    // Add a new passkey
    fireEvent.change(screen.getByLabelText("Device nickname (optional)"), {
      target: { value: "iPhone" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Add passkey" }));
    expect(await screen.findByText("iPhone")).toBeInTheDocument();

    // Rename existing passkey
    fireEvent.click(screen.getAllByRole("button", { name: "Rename" })[0]!);
    fireEvent.change(screen.getByLabelText("Passkey nickname"), {
      target: { value: "Work MacBook" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Save name" }));
    expect(await screen.findByText("Work MacBook")).toBeInTheDocument();

    // Remove succeeds once allowed
    rejectDelete = false;
    fireEvent.click(screen.getAllByRole("button", { name: "Remove" })[0]!);
    await waitFor(() => {
      expect(screen.queryByText("Work MacBook")).not.toBeInTheDocument();
    });
  });
});
