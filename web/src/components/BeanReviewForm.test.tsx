import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { BeanReviewForm } from "./BeanReviewForm";

afterEach(() => {
  vi.restoreAllMocks();
});

describe("BeanReviewForm", () => {
  it("submits coarse/binary ratings, personal tasting notes, and brew recipe while hiding visibility when solo", async () => {
    let putBody: Record<string, unknown> | null = null;
    vi.spyOn(globalThis, "fetch").mockImplementation(async (input) => {
      const url = new URL(
        typeof input === "string" ? input : input instanceof URL ? input.toString() : input.url,
      );
      if (url.pathname === "/api/v1/shops") {
        return new Response(JSON.stringify({ items: [], page: { next_cursor: null } }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }
      if (url.pathname === "/api/v1/beans/b1/reviews/me" && input instanceof Request) {
        putBody = (await input.clone().json()) as Record<string, unknown>;
        return new Response(
          JSON.stringify({
            id: "br1",
            bean_id: "b1",
            user_id: "u1",
            visibility: "public",
            overall_rating: 3,
            would_buy_again: false,
            personal_tasting_notes: ["White peach"],
            brew_method: "V60",
            recipe_notes: "15g / 250g",
            version: 1,
            created_at: "2026-02-01T00:00:00Z",
            updated_at: "2026-02-01T00:00:00Z",
          }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }
      return new Response("{}", { status: 404 });
    });

    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={qc}>
        <BeanReviewForm beanId="b1" existingReview={null} isMultiUser={false} />
      </QueryClientProvider>,
    );

    expect(screen.queryByRole("group", { name: "Bean review visibility" })).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Good" }));
    fireEvent.click(screen.getByRole("button", { name: "No" }));

    const noteInput = screen.getByLabelText(/Personal tasting notes/);
    fireEvent.change(noteInput, { target: { value: "White peach" } });
    fireEvent.keyDown(noteInput, { key: "Enter" });

    fireEvent.click(screen.getByRole("button", { name: /Brew recipe & sensory profile/ }));
    fireEvent.click(screen.getByRole("button", { name: "V60" }));
    fireEvent.change(screen.getByLabelText(/Recipe notes/), {
      target: { value: "15g / 250g" },
    });

    fireEvent.click(screen.getByRole("button", { name: "Save bean review" }));
    expect(await screen.findByText("Bean review saved.")).toBeInTheDocument();
    expect(putBody).toMatchObject({
      overall_rating: 3,
      would_buy_again: false,
      personal_tasting_notes: ["White peach"],
      brew_method: "V60",
      recipe_notes: "15g / 250g",
    });
  });
});
