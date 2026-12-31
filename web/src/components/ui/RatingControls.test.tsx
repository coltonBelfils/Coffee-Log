import { fireEvent, render, screen } from "@testing-library/react";
import { useState } from "react";
import { BinaryRatingControl } from "./BinaryRatingControl";
import { CoarseRatingControl, type CoarseValue } from "./CoarseRatingControl";

function BinaryHarness() {
  const [val, setVal] = useState<boolean | null>(null);
  return (
    <BinaryRatingControl
      label="Would return"
      value={val}
      onChange={setVal}
      negativeLabel="No"
      positiveLabel="Yes"
    />
  );
}

function CoarseHarness() {
  const [val, setVal] = useState<CoarseValue | null>(null);
  return <CoarseRatingControl label="Overall" value={val} onChange={setVal} />;
}

describe("BinaryRatingControl", () => {
  it("starts unrated, distinguishes negative from unrated, and clears on re-click", () => {
    render(<BinaryHarness />);
    const noBtn = screen.getByRole("button", { name: "No" });
    const yesBtn = screen.getByRole("button", { name: "Yes" });

    expect(screen.getByText("Not yet rated")).toBeInTheDocument();
    expect(noBtn).toHaveAttribute("aria-pressed", "false");
    expect(yesBtn).toHaveAttribute("aria-pressed", "false");

    fireEvent.click(noBtn);
    expect(noBtn).toHaveAttribute("aria-pressed", "true");
    expect(yesBtn).toHaveAttribute("aria-pressed", "false");
    expect(screen.queryByText("Not yet rated")).not.toBeInTheDocument();

    fireEvent.click(yesBtn);
    expect(noBtn).toHaveAttribute("aria-pressed", "false");
    expect(yesBtn).toHaveAttribute("aria-pressed", "true");

    fireEvent.click(yesBtn);
    expect(yesBtn).toHaveAttribute("aria-pressed", "false");
    expect(screen.getByText("Not yet rated")).toBeInTheDocument();
  });
});

describe("CoarseRatingControl", () => {
  it("supports bad, medium, good, and clearing back to not yet rated", () => {
    render(<CoarseHarness />);
    const badBtn = screen.getByRole("button", { name: "Bad" });
    const mediumBtn = screen.getByRole("button", { name: "Medium" });
    const goodBtn = screen.getByRole("button", { name: "Good" });

    expect(screen.getByText("Not yet rated")).toBeInTheDocument();

    fireEvent.click(badBtn);
    expect(badBtn).toHaveAttribute("aria-pressed", "true");

    fireEvent.click(mediumBtn);
    expect(mediumBtn).toHaveAttribute("aria-pressed", "true");
    expect(badBtn).toHaveAttribute("aria-pressed", "false");

    fireEvent.click(goodBtn);
    expect(goodBtn).toHaveAttribute("aria-pressed", "true");

    fireEvent.click(goodBtn);
    expect(goodBtn).toHaveAttribute("aria-pressed", "false");
    expect(screen.getByText("Not yet rated")).toBeInTheDocument();
  });
});
