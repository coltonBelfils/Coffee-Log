import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { describe, expect, it } from "vitest";
import { RegisterPage } from "./RegisterPage";

function renderAt(url: string) {
  render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter initialEntries={[url]}>
        <RegisterPage appName="Coffee Log" />
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

describe("RegisterPage", () => {
  it("fills in the code from an invite link", () => {
    renderAt("/register?invite=ABC%2B123");
    expect(screen.getByLabelText("Invite code")).toHaveValue("ABC+123");
    expect(screen.getByText("Filled in from your invite link.")).toBeInTheDocument();
  });

  it("starts empty without one", () => {
    renderAt("/register");
    expect(screen.getByLabelText("Invite code")).toHaveValue("");
  });
});
