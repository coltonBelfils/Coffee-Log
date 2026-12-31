import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { ShopReview } from "../api/client";
import { ShopReviewForm } from "./ShopReviewForm";

function renderForm(props: {
  shopId?: string;
  existingReview?: ShopReview | null;
  isMultiUser: boolean;
}) {
  const qc = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  });
  return render(
    <QueryClientProvider client={qc}>
      <ShopReviewForm
        shopId={props.shopId ?? "shop-1"}
        existingReview={props.existingReview ?? null}
        isMultiUser={props.isMultiUser}
      />
    </QueryClientProvider>,
  );
}

afterEach(() => {
  vi.restoreAllMocks();
});

describe("ShopReviewForm", () => {
  it("uses binary and 3-level coarse controls (no checkboxes), handles disclosure, and preserves false vs null on PUT", async () => {
    let submittedBody: Record<string, unknown> | null = null;
    vi.spyOn(globalThis, "fetch").mockImplementation(async (input, init) => {
      const url = typeof input === "string" ? input : input instanceof URL ? input.toString() : input.url;
      if (url.endsWith("/api/v1/shops/shop-1/reviews/me") && (init?.method === "PUT" || (input instanceof Request && input.method === "PUT"))) {
        const rawBody =
          typeof init?.body === "string"
            ? init.body
            : input instanceof Request
              ? await input.clone().text()
              : "{}";
        submittedBody = JSON.parse(rawBody) as Record<string, unknown>;
        return new Response(
          JSON.stringify({
            id: "rev-1",
            shop_id: "shop-1",
            user_id: "u1",
      author_display_name: "Owner",
            visibility: "public",
            overall_rating: 3,
            coffee_quality: null,
            would_return: false,
            worth_a_detour: null,
            noise_level: 1,
            body: "Clean washed Ethiopia.",
            version: 1,
            created_at: "2026-01-01T00:00:00Z",
            updated_at: "2026-01-01T00:00:00Z",
          }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }
      return new Response("{}", { status: 404 });
    });

    renderForm({ isMultiUser: false });

    // No checkbox inputs for binary verdicts (ADR-0003).
    expect(screen.queryAllByRole("checkbox")).toHaveLength(0);
    // Solo mode hides visibility selector.
    expect(screen.queryByRole("group", { name: "Review visibility" })).not.toBeInTheDocument();

    // Select Overall -> Good (3).
    const overallGroup = screen.getByRole("group", { name: "Overall" });
    fireEvent.click(within(overallGroup).getByRole("button", { name: "Good" }));

    // Select Would return -> No (false), and verify Worth a detour toggles Yes -> cleared back to null.
    const returnGroup = screen.getByRole("group", { name: "Would return" });
    fireEvent.click(within(returnGroup).getByRole("button", { name: "No" }));

    const detourGroup = screen.getByRole("group", { name: "Worth a detour" });
    fireEvent.click(within(detourGroup).getByRole("button", { name: "Yes" }));
    fireEvent.click(within(detourGroup).getByRole("button", { name: "Yes" }));
    expect(within(detourGroup).getByText("Not yet rated")).toBeInTheDocument();

    // Expand progressive disclosure for detailed ratings & observations.
    const toggle = screen.getByRole("button", { name: /Detailed ratings & observations/ });
    expect(toggle).toHaveAttribute("aria-expanded", "false");
    fireEvent.click(toggle);
    expect(toggle).toHaveAttribute("aria-expanded", "true");

    const noiseGroup = screen.getByRole("group", { name: "Noise level" });
    fireEvent.click(within(noiseGroup).getByRole("button", { name: "Quiet" }));

    fireEvent.change(screen.getByLabelText("Review notes"), {
      target: { value: "  Clean washed Ethiopia.  " },
    });

    fireEvent.click(screen.getByRole("button", { name: "Save review" }));

    expect(await screen.findByText("Review saved.")).toBeInTheDocument();
    expect(submittedBody).toMatchObject({
      visibility: "public",
      overall_rating: 3,
      coffee_quality: null,
      would_return: false,
      worth_a_detour: null,
      atmosphere: null,
      noise_level: 1,
      seating_availability: null,
      wifi_reliability: null,
      body: "Clean washed Ethiopia.",
      pros: null,
      cons: null,
    });
  });

  it("shows visibility selector in multi-user mode and deletes existing review with confirmation", async () => {
    let deleteCalled = false;
    vi.spyOn(globalThis, "fetch").mockImplementation(async (input, init) => {
      const url = typeof input === "string" ? input : input instanceof URL ? input.toString() : input.url;
      const method = init?.method ?? (input instanceof Request ? input.method : "GET");
      if (url.endsWith("/api/v1/shops/shop-1/reviews/me") && method === "DELETE") {
        deleteCalled = true;
        return new Response(null, { status: 204 });
      }
      return new Response("{}", { status: 404 });
    });

    const existing: ShopReview = {
      id: "rev-existing",
      shop_id: "shop-1",
      user_id: "u1",
      author_display_name: "Owner",
      visibility: "private",
      overall_rating: 2,
      would_return: true,
      noise_level: 3,
      pros: "Great natural light",
      version: 2,
      created_at: "2026-01-01T00:00:00Z",
      updated_at: "2026-01-02T00:00:00Z",
    };

    renderForm({ isMultiUser: true, existingReview: existing });

    // Multi-user mode shows visibility control reflecting existing state.
    const visGroup = screen.getByRole("group", { name: "Review visibility" });
    expect(within(visGroup).getByRole("button", { name: "Private" })).toHaveAttribute(
      "aria-pressed",
      "true",
    );

    // Existing detailed observation expands disclosure automatically.
    expect(
      screen.getByRole("button", { name: /Detailed ratings & observations/ }),
    ).toHaveAttribute("aria-expanded", "true");

    // Two-step deletion confirmation.
    fireEvent.click(screen.getByRole("button", { name: "Delete review" }));
    expect(screen.getByText("Delete your review?")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Confirm delete" }));

    await waitFor(() => expect(deleteCalled).toBe(true));
    expect(await screen.findByText("Review deleted.")).toBeInTheDocument();
  });
});
