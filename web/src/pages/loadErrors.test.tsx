import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import type { ReactElement } from "react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, expect, it, vi } from "vitest";
import { ThemeProvider } from "../state/theme";
import { BeansLibraryPage } from "./BeansLibraryPage";
import { ExplorePage } from "./ExplorePage";
import { RoastersPage } from "./RoastersPage";
import { VisitsDiaryPage } from "./VisitsDiaryPage";

vi.mock("../components/ShopMap", () => ({ ShopMap: () => null }));

afterEach(() => vi.restoreAllMocks());

// Offline, a page that was never opened has no saved copy. That must not read as "you have none".
it.each<[string, ReactElement]>([
  ["coffee shops", <ExplorePage />],
  ["beans", <BeansLibraryPage />],
  ["roasters", <RoastersPage />],
  ["visit diary", <VisitsDiaryPage />],
])("does not claim there are no %s when they couldn't be loaded", async (name, page) => {
  vi.spyOn(globalThis, "fetch").mockRejectedValue(new TypeError("Failed to fetch"));
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <ThemeProvider>
        <MemoryRouter>{page}</MemoryRouter>
      </ThemeProvider>
    </QueryClientProvider>,
  );
  expect(await screen.findByText(new RegExp(`Unable to load ${name}`))).toBeInTheDocument();
  expect(screen.queryByText(/\b0 (shops|beans|roasters|check-ins)/)).not.toBeInTheDocument();
  expect(screen.queryByText(/\byet$/)).not.toBeInTheDocument();
});
