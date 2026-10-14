import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { I18nProvider } from "../i18n";
import { PhaseTrack } from "./project-bits";

describe("PhaseTrack", () => {
  it("marks the current phase and shows progress", () => {
    render(
      <I18nProvider>
        <PhaseTrack
          phases={[
            { id: "a", label: "Brief intake" },
            { id: "b", label: "Concept" },
            { id: "c", label: "Design development" },
          ]}
          current="b"
        />
      </I18nProvider>,
    );
    expect(screen.getByText("Phase 2 of 3")).toBeInTheDocument();
    const current = screen.getByText("Concept").closest("li");
    expect(current).toHaveAttribute("aria-current", "step");
    expect(screen.getByText("Brief intake").closest("li")).not.toHaveAttribute("aria-current");
  });
});
