import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ListsServer, listOwner, makeItem, makeList } from "../test/listsServer";
import { SaveToListControl } from "./SaveToListControl";

function renderControl(server: ListsServer, isMultiUser = false) {
  vi.spyOn(globalThis, "fetch").mockImplementation(server.fetch);
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={qc}>
      <SaveToListControl
        targetType="shop"
        targetId="s1"
        targetName="Onyx"
        currentUser={listOwner}
        isMultiUser={isMultiUser}
      />
      <button type="button">Elsewhere</button>
    </QueryClientProvider>,
  );
  return screen.getByRole("button", { name: "Save to list" });
}

function twoLists() {
  return new ListsServer(
    [
      makeList({ id: "fav", name: "Favorites", is_system: true, system_kind: "favorites" }),
      makeList({ id: "want", name: "Want to Try", is_system: true, system_kind: "want_to_try" }),
    ],
    [makeItem({ list_id: "fav", target_id: "s1", name: "Onyx" })],
  );
}

afterEach(() => {
  vi.restoreAllMocks();
});

describe("SaveToListControl", () => {
  it("loads lists only once it is opened", async () => {
    const server = twoLists();
    const trigger = renderControl(server);
    expect(trigger).toHaveAttribute("aria-expanded", "false");
    expect(server.requests).toHaveLength(0);

    fireEvent.click(trigger);
    expect(await screen.findByRole("checkbox", { name: "Favorites" })).toBeChecked();
    expect(screen.getByRole("checkbox", { name: "Want to Try" })).not.toBeChecked();
    expect(trigger).toHaveAttribute("aria-expanded", "true");
  });

  it("adds to and removes from a list", async () => {
    const server = twoLists();
    fireEvent.click(renderControl(server));

    fireEvent.click(await screen.findByRole("checkbox", { name: "Want to Try" }));
    await waitFor(() => expect(server.items.map((it) => it.list_id)).toContain("want"));
    await waitFor(() => expect(screen.getByRole("checkbox", { name: "Want to Try" })).toBeChecked());

    fireEvent.click(screen.getByRole("checkbox", { name: "Favorites" }));
    await waitFor(() => expect(server.items.map((it) => it.list_id)).toEqual(["want"]));
    await waitFor(() =>
      expect(screen.getByRole("checkbox", { name: "Favorites" })).not.toBeChecked(),
    );
  });

  it("puts the checkbox back and explains when saving fails", async () => {
    const server = twoLists();
    fireEvent.click(renderControl(server));
    server.failNext = "PUT /lists/want/items/shop/s1";

    fireEvent.click(await screen.findByRole("checkbox", { name: "Want to Try" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("Something broke");
    expect(screen.getByRole("checkbox", { name: "Want to Try" })).not.toBeChecked();
  });

  it("creates a list and saves into it in one step", async () => {
    const server = twoLists();
    fireEvent.click(renderControl(server));

    const input = await screen.findByLabelText("New list");
    fireEvent.change(input, { target: { value: "  Date spots " } });
    fireEvent.click(screen.getByRole("button", { name: "Create & save" }));

    expect(await screen.findByRole("checkbox", { name: "Date spots" })).toBeChecked();
    expect(input).toHaveValue("");
  });

  it("closes on Escape and returns focus to the trigger", async () => {
    const trigger = renderControl(twoLists());
    fireEvent.click(trigger);
    const dialog = await screen.findByRole("dialog", { name: "Save Onyx to a list" });
    expect(dialog).toContainElement(document.activeElement as HTMLElement);

    fireEvent.keyDown(dialog, { key: "Escape" });
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(trigger).toHaveFocus();
  });

  it("closes without stealing focus when the user clicks elsewhere", async () => {
    const trigger = renderControl(twoLists());
    fireEvent.click(trigger);
    await screen.findByRole("dialog");

    fireEvent.pointerDown(screen.getByRole("button", { name: "Elsewhere" }));
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(trigger).not.toHaveFocus();
  });

  it("offers a retry when lists cannot be loaded", async () => {
    const server = twoLists();
    server.failNext = "GET /lists";
    fireEvent.click(renderControl(server));

    fireEvent.click(await screen.findByRole("button", { name: "Retry" }));
    expect(await screen.findByRole("checkbox", { name: "Favorites" })).toBeInTheDocument();
  });

  it("marks shared lists for multi-user installs and never offers other people's lists", async () => {
    const server = twoLists();
    server.lists.push(
      makeList({ id: "mine", name: "City guide", visibility: "public" }),
      makeList({ id: "theirs", name: "Sam's picks", owner_id: "u2", visibility: "public" }),
    );
    fireEvent.click(renderControl(server, true));

    expect(await screen.findByRole("checkbox", { name: "City guide Public" })).toBeInTheDocument();
    expect(screen.queryByText("Sam's picks")).not.toBeInTheDocument();
  });

  it("shows no sharing labels in solo mode", async () => {
    const server = twoLists();
    server.lists.push(makeList({ id: "mine", name: "City guide", visibility: "public" }));
    fireEvent.click(renderControl(server));

    expect(await screen.findByRole("checkbox", { name: "City guide" })).toBeInTheDocument();
  });
});
