import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { Photo, User } from "../api/client";
import { PhotoGallery } from "./PhotoGallery";

const owner: User = {
  id: "u1",
  email: "owner@example.com",
  display_name: "Owner",
  role: "member",
  created_at: "2026-01-01T00:00:00Z",
};

const otherMember: User = {
  id: "u2",
  email: "other@example.com",
  display_name: "Other",
  role: "member",
  created_at: "2026-01-01T00:00:00Z",
};

const photos: Photo[] = [
  {
    id: "p1",
    target_type: "shop",
    target_id: "shop-1",
    category: "exterior",
    uploaded_by: "u1",
    visibility: "public",
    mime_type: "image/jpeg",
    width: 1600,
    height: 1200,
    size_bytes: 123456,
    caption: "Storefront awning",
    url: "/api/v1/photos/p1/file",
    thumb_url: "/api/v1/photos/p1/thumb",
    created_at: "2026-01-05T12:00:00Z",
  },
  {
    id: "p2",
    target_type: "shop",
    target_id: "shop-1",
    category: "drink",
    uploaded_by: "u1",
    visibility: "public",
    mime_type: "image/png",
    width: 800,
    height: 800,
    size_bytes: 65432,
    caption: "Cortado art",
    url: "/api/v1/photos/p2/file",
    thumb_url: "/api/v1/photos/p2/thumb",
    created_at: "2026-01-06T12:00:00Z",
  },
];

function renderGallery(opts: {
  photos?: Photo[];
  currentUser?: User | null;
  isMultiUser?: boolean;
}) {
  const qc = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  });
  return render(
    <QueryClientProvider client={qc}>
      <PhotoGallery
        shopId="shop-1"
        shopName="Heart Roasters"
        photos={opts.photos ?? photos}
        currentUser={opts.currentUser === undefined ? owner : opts.currentUser}
        isMultiUser={opts.isMultiUser ?? false}
      />
    </QueryClientProvider>,
  );
}

afterEach(() => {
  vi.restoreAllMocks();
});

describe("PhotoGallery", () => {
  it("filters photos by category and opens/closes lightbox with Escape", async () => {
    renderGallery({});

    expect(screen.getByText("Storefront awning")).toBeInTheDocument();
    expect(screen.getByText("Cortado art")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Drink (1)" }));
    expect(screen.queryByText("Storefront awning")).not.toBeInTheDocument();
    expect(screen.getByText("Cortado art")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "All (2)" }));
    const firstTrigger = screen.getByRole("button", { name: "View Storefront awning" });
    firstTrigger.focus();
    fireEvent.click(firstTrigger);

    const dialog = screen.getByRole("dialog", { name: "Photo preview" });
    expect(dialog).toBeInTheDocument();
    expect(screen.getByText("1 / 2")).toBeInTheDocument();
    expect(screen.getByText(/1600 × 1200/)).toBeInTheDocument();

    fireEvent.keyDown(window, { key: "ArrowRight" });
    expect(screen.getByText("2 / 2")).toBeInTheDocument();
    expect(screen.getByText(/800 × 800/)).toBeInTheDocument();

    fireEvent.keyDown(window, { key: "ArrowLeft" });
    expect(screen.getByText("1 / 2")).toBeInTheDocument();

    fireEvent.keyDown(window, { key: "Escape" });
    expect(screen.queryByRole("dialog", { name: "Photo preview" })).not.toBeInTheDocument();
    await waitFor(() => expect(firstTrigger).toHaveFocus());
  });

  it("uploads a categorized photo via FormData and surfaces 422 problem errors", async () => {
    let capturedForm: FormData | null = null;
    let shouldFail = false;

    vi.spyOn(globalThis, "fetch").mockImplementation(async (input, init) => {
      const url = typeof input === "string" ? input : input instanceof URL ? input.toString() : input.url;
      if (url.endsWith("/api/v1/photos") && init?.method === "POST") {
        capturedForm = init.body as FormData;
        if (shouldFail) {
          return new Response(
            JSON.stringify({
              type: "about:blank",
              title: "Validation Failed",
              status: 422,
              detail: "unsupported image type",
            }),
            { status: 422, headers: { "Content-Type": "application/problem+json" } },
          );
        }
        return new Response(JSON.stringify(photos[0]), {
          status: 201,
          headers: { "Content-Type": "application/json" },
        });
      }
      return new Response("{}", { status: 404 });
    });

    renderGallery({ photos: [] });
    expect(screen.getByText(/No photos yet/)).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Add photo" }));
    const file = new File(["fake-image"], "espresso.jpg", { type: "image/jpeg" });
    fireEvent.change(screen.getByLabelText("Photo file"), { target: { files: [file] } });
    fireEvent.change(screen.getByLabelText("Category"), { target: { value: "drink" } });
    fireEvent.change(screen.getByLabelText("Caption (optional)"), {
      target: { value: "Morning espresso" },
    });

    shouldFail = true;
    fireEvent.click(screen.getByRole("button", { name: "Upload photo" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("unsupported image type");

    shouldFail = false;
    fireEvent.click(screen.getByRole("button", { name: "Upload photo" }));
    expect(await screen.findByText("Photo uploaded.")).toBeInTheDocument();

    expect(capturedForm).not.toBeNull();
    expect(capturedForm!.get("target_type")).toBe("shop");
    expect(capturedForm!.get("target_id")).toBe("shop-1");
    expect(capturedForm!.get("category")).toBe("drink");
    expect(capturedForm!.get("caption")).toBe("Morning espresso");
    expect(capturedForm!.get("visibility")).toBe("public");
  });

  it("allows owner to delete photo with confirmation and hides Delete for non-owner member", async () => {
    let deletedUrl = "";
    vi.spyOn(globalThis, "fetch").mockImplementation(async (input, init) => {
      const url = typeof input === "string" ? input : input instanceof URL ? input.toString() : input.url;
      const method = init?.method ?? (input instanceof Request ? input.method : "GET");
      if (method === "DELETE" && url.includes("/api/v1/photos/p1")) {
        deletedUrl = url;
        return new Response(null, { status: 204 });
      }
      return new Response("{}", { status: 404 });
    });

    const { unmount } = renderGallery({ currentUser: otherMember });
    expect(screen.queryByRole("button", { name: "Delete" })).not.toBeInTheDocument();
    unmount();

    renderGallery({ currentUser: owner });
    const deleteButtons = screen.getAllByRole("button", { name: "Delete" });
    fireEvent.click(deleteButtons[0]!);
    fireEvent.click(screen.getByRole("button", { name: "Confirm delete" }));

    await waitFor(() => expect(deletedUrl).toContain("/api/v1/photos/p1"));
    expect(await screen.findByText("Photo deleted.")).toBeInTheDocument();
  });
});
