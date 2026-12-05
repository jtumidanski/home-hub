import { describe, it, expect } from "vitest";
import { render, screen, fireEvent } from "@testing-library/react";
import { useForm } from "react-hook-form";
import { z } from "zod";
import { ZodFormFields } from "../zod-form";

const schema = z.object({ done: z.boolean(), title: z.string() });
type Values = z.infer<typeof schema>;

function Harness() {
  const form = useForm<Values>({ defaultValues: { done: false, title: "" } });
  return <ZodFormFields schema={schema} form={form} />;
}

describe("ZodFormFields", () => {
  it("renders booleans as an accessible checkbox that toggles", () => {
    render(<Harness />);
    const box = screen.getByRole("checkbox", { name: "Done" });
    expect(box).toHaveAttribute("aria-checked", "false");
    fireEvent.click(box);
    expect(screen.getByRole("checkbox", { name: "Done" })).toHaveAttribute("aria-checked", "true");
  });

  it("renders strings with the shared Input primitive", () => {
    render(<Harness />);
    expect(screen.getByTestId("zod-field-title")).toHaveAttribute("data-slot", "input");
  });

  it("associates labels with text inputs and radio groups (DA-052)", () => {
    const rich = z.object({ title: z.string(), mode: z.enum(["a", "b"]) });
    function RichHarness() {
      const form = useForm<z.infer<typeof rich>>({ defaultValues: { title: "", mode: "a" } });
      return <ZodFormFields schema={rich} form={form} />;
    }
    render(<RichHarness />);
    expect(screen.getByRole("textbox", { name: "Title" })).toBe(screen.getByTestId("zod-field-title"));
    expect(screen.getByRole("radiogroup", { name: "Mode" })).toBeInTheDocument();
  });

  describe("array of enum", () => {
    const arraySchema = z.object({
      teams: z
        .array(z.enum(["KC", "LAR", "SF"]))
        .max(2)
        .meta({ optionLabels: { KC: "Kansas City Chiefs" } })
        .default([]),
    });
    function ArrayHarness() {
      const form = useForm<z.infer<typeof arraySchema>>({ defaultValues: { teams: [] } });
      return (
        <>
          <ZodFormFields schema={arraySchema} form={form} />
          <output data-testid="value">{JSON.stringify(form.watch("teams"))}</output>
        </>
      );
    }

    it("renders labelled checkboxes under a legend", () => {
      render(<ArrayHarness />);
      expect(screen.getByRole("checkbox", { name: "Kansas City Chiefs" })).toBeInTheDocument();
      expect(screen.getByRole("checkbox", { name: "LAR" })).toBeInTheDocument();
      expect(screen.getByRole("checkbox", { name: "SF" })).toBeInTheDocument();
      expect(screen.getByRole("group", { name: "Teams" })).toBeInTheDocument();
    });

    it("keeps enum order and toggles off", () => {
      render(<ArrayHarness />);
      fireEvent.click(screen.getByRole("checkbox", { name: "SF" }));
      fireEvent.click(screen.getByRole("checkbox", { name: "Kansas City Chiefs" }));
      expect(screen.getByTestId("value")).toHaveTextContent('["KC","SF"]');
      fireEvent.click(screen.getByRole("checkbox", { name: "Kansas City Chiefs" }));
      expect(screen.getByTestId("value")).toHaveTextContent('["SF"]');
    });

    it("disables unchecked boxes at max and shows the hint", () => {
      render(<ArrayHarness />);
      fireEvent.click(screen.getByRole("checkbox", { name: "Kansas City Chiefs" }));
      fireEvent.click(screen.getByRole("checkbox", { name: "SF" }));
      expect(screen.getByRole("checkbox", { name: "LAR" })).toHaveAttribute("aria-disabled", "true");
      expect(screen.getByText("2 / 2 selected")).toBeInTheDocument();
    });

    it("falls back to JSON textarea for arrays of non-enums", () => {
      const s = z.object({ tags: z.array(z.string()) });
      function H() {
        const form = useForm<z.infer<typeof s>>({ defaultValues: { tags: [] } });
        return <ZodFormFields schema={s} form={form} />;
      }
      render(<H />);
      expect(screen.getByText("Unsupported field type (array); edit as JSON.")).toBeInTheDocument();
    });
  });
});
