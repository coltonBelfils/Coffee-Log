import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ListsServer, listOwner, makeItem, makeList } from "../test/listsServer";
import { ListsPage } from "./ListsPage";

function renderPage(server: ListsServer, userCount = 1) {
  vi.spyOn(globalThis, "fetch").mockImplementation(server.fetch);
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={["/lists"]}>
        <Routes>
          <Route path="/lists" element={<ListsPage currentUser={listOwner} userCount={userCount} />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

function sampleServer() {
  return new ListsServer(
    [
      makeList({ id: "fav", name: "Favorites", is_system: true, system_kind: "favorites" }),
      makeList({ id: "guide", name: "City guide", description: "Downtown walk", visibility: "public" }),
      makeList({
        id: "theirs",
        name: "Sam's picks",
        owner_id: "u2",
        owner_display_name: "Sam",
        visibility: "public",
      }),
    ],
    [makeItem({ list_id: "fav", target_id: "s1", name: "Onyx" })],
  );
}

afterEach(() => {
  vi.restoreAllMocks();
});

describe("ListsPage", () => {
  it("links to each list with its item count and no sharing chrome in solo mode", async () => {
    renderPage(sampleServer());

    expect(await screen.findByRole("link", { name: "Favorites" })).toHaveAttribute("href", "/lists/fav");
    expect(screen.getByText("1 item")).toBeInTheDocument();
    expect(screen.getByText("Downtown walk")).toBeInTheDocument();
    expect(screen.queryByText("Public")).not.toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: "From other members" })).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "New list" }));
    expect(screen.queryByRole("group", { name: "List visibility" })).not.toBeInTheDocument();
  });

  it("separates other members' shared lists in multi-user mode", async () => {
    renderPage(sampleServer(), 2);

    expect(await screen.findByRole("heading", { name: "From other members" })).toBeInTheDocument();
    expect(screen.getByText("By Sam")).toBeInTheDocument();
    expect(screen.getAllByText("Public")).toHaveLength(1);
  });

  it("creates a list, private unless the user shares it", async () => {
    const server = sampleServer();
    renderPage(server, 2);
    await screen.findByRole("link", { name: "Favorites" });

    fireEvent.click(screen.getByRole("button", { name: "New list" }));
    expect(screen.getByRole("button", { name: "Private" })).toHaveAttribute("aria-pressed", "true");
    fireEvent.change(screen.getByLabelText("Name"), { target: { value: "Road trip" } });
    fireEvent.click(screen.getByRole("button", { name: "Create list" }));

    expect(await screen.findByRole("link", { name: "Road trip" })).toBeInTheDocument();
    expect(server.lists.at(-1)).toMatchObject({ name: "Road trip", visibility: "private" });
    await waitFor(() => expect(screen.getByRole("button", { name: "New list" })).toHaveFocus());
  });

  it("asks for a name before sending anything", async () => {
    const server = sampleServer();
    renderPage(server);
    await screen.findByRole("link", { name: "Favorites" });

    fireEvent.click(screen.getByRole("button", { name: "New list" }));
    fireEvent.change(screen.getByLabelText("Name"), { target: { value: "   " } });
    fireEvent.click(screen.getByRole("button", { name: "Create list" }));

    expect(await screen.findByRole("alert")).toHaveTextContent("Give the list a name.");
    expect(server.count("POST")).toBe(0);
  });

  it("offers a retry when lists cannot be loaded", async () => {
    const server = sampleServer();
    server.failNext = "GET /lists";
    renderPage(server);

    fireEvent.click(await screen.findByRole("button", { name: "Retry" }));
    expect(await screen.findByRole("link", { name: "Favorites" })).toBeInTheDocument();
  });
});
