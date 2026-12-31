import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ListsServer, listOwner, makeItem, makeList } from "../test/listsServer";
import { ListDetailPage } from "./ListDetailPage";

function renderPage(server: ListsServer, listId: string, userCount = 1) {
  vi.spyOn(globalThis, "fetch").mockImplementation(server.fetch);
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={[`/lists/${listId}`]}>
        <Routes>
          <Route path="/lists" element={<p>All lists</p>} />
          <Route
            path="/lists/:listId"
            element={<ListDetailPage currentUser={listOwner} userCount={userCount} />}
          />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

function sampleServer() {
  return new ListsServer(
    [
      makeList({ id: "fav", name: "Favorites", is_system: true, system_kind: "favorites" }),
      makeList({ id: "guide", name: "City guide", description: "Downtown walk" }),
      makeList({
        id: "theirs",
        name: "Sam's picks",
        owner_id: "u2",
        owner_display_name: "Sam",
        visibility: "public",
      }),
    ],
    [
      makeItem({ list_id: "guide", target_id: "s1", name: "Onyx", subtitle: "Rogers" }),
      makeItem({ list_id: "guide", target_type: "bean", target_id: "b1", name: "Geometry" }),
      makeItem({ list_id: "guide", target_type: "roaster", target_id: "r1", name: "Heart" }),
      makeItem({
        list_id: "guide",
        target_type: "menu_item",
        target_id: "m1",
        name: "Cortado",
        shop_id: "s9",
      }),
      makeItem({ list_id: "theirs", target_id: "s1", name: "Onyx" }),
    ],
  );
}

afterEach(() => {
  vi.restoreAllMocks();
});

describe("ListDetailPage", () => {
  it("links every kind of item to where it lives", async () => {
    renderPage(sampleServer(), "guide");

    expect(await screen.findByRole("heading", { name: "City guide" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Onyx" })).toHaveAttribute("href", "/shops/s1");
    expect(screen.getByRole("link", { name: "Geometry" })).toHaveAttribute("href", "/beans/b1");
    expect(screen.getByRole("link", { name: "Heart" })).toHaveAttribute("href", "/roasters/r1");
    expect(screen.getByRole("link", { name: "Cortado" })).toHaveAttribute("href", "/shops/s9");
    expect(screen.getByText("Rogers")).toBeInTheDocument();
    expect(screen.queryByText("Private")).not.toBeInTheDocument();
  });

  it("removes an item and can undo it", async () => {
    const server = sampleServer();
    renderPage(server, "guide");

    fireEvent.click(await screen.findByRole("button", { name: "Remove Onyx" }));
    const undo = await screen.findByRole("button", { name: "Undo" });
    expect(undo).toHaveFocus();
    await waitFor(() => expect(screen.queryByRole("link", { name: "Onyx" })).not.toBeInTheDocument());

    fireEvent.click(undo);
    await waitFor(() =>
      expect(server.items.some((it) => it.list_id === "guide" && it.target_id === "s1")).toBe(true),
    );
    expect(await screen.findByRole("button", { name: "Remove Item s1" })).toBeInTheDocument();
  });

  it("edits the name and description", async () => {
    const server = sampleServer();
    renderPage(server, "guide");

    fireEvent.click(await screen.findByRole("button", { name: "Edit list" }));
    fireEvent.change(screen.getByLabelText("Name"), { target: { value: "Uptown" } });
    fireEvent.change(screen.getByLabelText("Description (optional)"), { target: { value: "" } });
    fireEvent.click(screen.getByRole("button", { name: "Save changes" }));

    expect(await screen.findByRole("heading", { name: "Uptown" })).toBeInTheDocument();
    expect(server.requests.find((r) => r.method === "PATCH")?.body).toEqual({
      name: "Uptown",
      description: null,
    });
  });

  it("deletes a custom list only after confirmation", async () => {
    const server = sampleServer();
    renderPage(server, "guide");

    fireEvent.click(await screen.findByRole("button", { name: "Delete list" }));
    expect(server.count("DELETE")).toBe(0);
    fireEvent.click(screen.getByRole("button", { name: "Confirm delete" }));

    expect(await screen.findByText("All lists")).toBeInTheDocument();
    expect(server.lists.map((l) => l.id)).not.toContain("guide");
  });

  it("lets a built-in list be made public but not renamed or deleted", async () => {
    const server = sampleServer();
    renderPage(server, "fav", 2);

    fireEvent.click(await screen.findByRole("button", { name: "Edit list" }));
    expect(screen.queryByLabelText("Name")).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Delete list" })).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Public" }));
    fireEvent.click(screen.getByRole("button", { name: "Save changes" }));
    await waitFor(() => expect(server.lists[0]?.visibility).toBe("public"));
    expect(server.requests.find((r) => r.method === "PATCH")?.body).not.toHaveProperty("name");
  });

  it("is read-only for someone else's shared list", async () => {
    renderPage(sampleServer(), "theirs", 2);

    expect(await screen.findByText("By Sam")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Edit list" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /^Remove/ })).not.toBeInTheDocument();
  });

  it("explains how to fill an empty list", async () => {
    renderPage(sampleServer(), "fav");
    expect(await screen.findByText(/Nothing saved here yet/)).toBeInTheDocument();
  });

  it("explains when a list is missing", async () => {
    renderPage(sampleServer(), "nope");
    expect(await screen.findByText("List not found")).toBeInTheDocument();
  });
});
