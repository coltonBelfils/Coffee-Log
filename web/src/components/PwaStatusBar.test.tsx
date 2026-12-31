import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { DEFAULT_PWA, PwaContext, type PwaState } from "../state/pwa";
import { PwaStatusBar } from "./PwaStatusBar";

function show(state: Partial<PwaState>) {
  return render(
    <PwaContext.Provider value={{ ...DEFAULT_PWA, ...state }}>
      <PwaStatusBar appName="Roastbook" />
    </PwaContext.Provider>,
  );
}

describe("PwaStatusBar", () => {
  it("shows nothing when connected and up to date", () => {
    show({});
    expect(screen.getByRole("status")).toBeEmptyDOMElement();
  });

  it("says you're offline and what still works", () => {
    show({ connection: "offline" });
    expect(screen.getByRole("status")).toHaveTextContent(/You're offline/);
    expect(screen.getByRole("status")).toHaveTextContent(/can't save changes/i);
    expect(screen.queryByRole("button", { name: "Try again" })).not.toBeInTheDocument();
  });

  it("offers another try when the device is online but the server isn't answering", async () => {
    const retryConnection = vi.fn();
    show({ connection: "unreachable", retryConnection });
    expect(screen.getByRole("status")).toHaveTextContent(/Can't reach the server/);
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    expect(retryConnection).toHaveBeenCalledTimes(1);
    expect(screen.getByRole("button", { name: "Try again" })).toBeDisabled();
    await waitFor(() => expect(screen.getByRole("button", { name: "Try again" })).toBeEnabled());
  });

  it("offers a new version by app name without forcing it", () => {
    const applyUpdate = vi.fn();
    const dismissUpdate = vi.fn();
    show({ updateReady: true, applyUpdate, dismissUpdate });
    expect(screen.getByRole("status")).toHaveTextContent("A new version of Roastbook is ready.");
    fireEvent.click(screen.getByRole("button", { name: "Later" }));
    fireEvent.click(screen.getByRole("button", { name: "Reload" }));
    expect(dismissUpdate).toHaveBeenCalledTimes(1);
    expect(applyUpdate).toHaveBeenCalledTimes(1);
  });

  it("puts a lost connection ahead of an update", () => {
    show({ connection: "offline", updateReady: true });
    expect(screen.queryByRole("button", { name: "Reload" })).not.toBeInTheDocument();
  });
});
