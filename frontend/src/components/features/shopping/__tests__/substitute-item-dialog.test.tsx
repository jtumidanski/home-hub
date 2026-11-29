import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { SubstituteItemDialog } from "../substitute-item-dialog";
import type { NestedShoppingItem } from "@/types/models/shopping";

const mockMutateAsync = vi.fn();

vi.mock("@/lib/hooks/api/use-shopping", () => ({
  useSubstituteShoppingItem: () => ({ mutateAsync: mockMutateAsync, isPending: false }),
}));

vi.mock("@/lib/hooks/api/use-ingredient-categories", () => ({
  useIngredientCategories: () => ({
    data: {
      data: [
        { id: "cat-produce", type: "ingredient-categories", attributes: { name: "Produce" } },
        { id: "cat-dairy", type: "ingredient-categories", attributes: { name: "Dairy" } },
      ],
    },
  }),
}));

function makeItem(overrides: Partial<NestedShoppingItem> = {}): NestedShoppingItem {
  return {
    id: "i1",
    name: "red onion",
    quantity: "1 cup",
    category_id: null,
    category_name: null,
    category_sort_order: null,
    checked: false,
    position: 0,
    is_substituted: false,
    original_name: null,
    original_quantity: null,
    ...overrides,
  } as NestedShoppingItem;
}

describe("SubstituteItemDialog", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    window.HTMLElement.prototype.hasPointerCapture = vi.fn();
    window.HTMLElement.prototype.setPointerCapture = vi.fn();
    window.HTMLElement.prototype.releasePointerCapture = vi.fn();
    window.HTMLElement.prototype.scrollIntoView = vi.fn();
  });

  it("shows original name and quantity for an unsubstituted item", () => {
    render(<SubstituteItemDialog listId="l1" item={makeItem()} onOpenChange={vi.fn()} />);
    expect(screen.getByText("Replacing: red onion · 1 cup")).toBeInTheDocument();
  });

  it("shows the original name without a separator when original quantity is null", () => {
    const item = makeItem({
      name: "shallots",
      original_name: "red onion",
      original_quantity: null,
      quantity: "2",
      is_substituted: true,
    });
    render(<SubstituteItemDialog listId="l1" item={item} onOpenChange={vi.fn()} />);
    const text = screen.getByText(/Replacing:/).textContent;
    expect(text).toBe("Replacing: red onion");
    expect(text).not.toContain("·");
  });

  it("requires a name", async () => {
    const user = userEvent.setup();
    render(<SubstituteItemDialog listId="l1" item={makeItem()} onOpenChange={vi.fn()} />);
    await user.click(screen.getByRole("button", { name: "Substitute" }));
    expect(await screen.findByText("Name is required")).toBeInTheDocument();
    expect(mockMutateAsync).not.toHaveBeenCalled();
  });

  it("submits with auto category omitting category_id and closes", async () => {
    mockMutateAsync.mockResolvedValue({});
    const onOpenChange = vi.fn();
    const user = userEvent.setup();
    render(<SubstituteItemDialog listId="l1" item={makeItem()} onOpenChange={onOpenChange} />);
    await user.type(screen.getByLabelText("Substitute"), "shallots");
    await user.click(screen.getByRole("button", { name: "Substitute" }));
    await waitFor(() => expect(onOpenChange).toHaveBeenCalledWith(false));
    expect(mockMutateAsync).toHaveBeenCalledWith({ itemId: "i1", attrs: { name: "shallots" } });
    const attrs = mockMutateAsync.mock.calls[0]?.[0].attrs;
    expect("category_id" in attrs).toBe(false);
  });

  it("submits the chosen category", async () => {
    mockMutateAsync.mockResolvedValue({});
    const user = userEvent.setup();
    render(<SubstituteItemDialog listId="l1" item={makeItem()} onOpenChange={vi.fn()} />);
    await user.type(screen.getByLabelText("Substitute"), "shallots");
    await user.click(screen.getByRole("combobox", { name: "Category" }));
    await user.click(await screen.findByRole("option", { name: "Produce" }));
    await user.click(screen.getByRole("button", { name: "Substitute" }));
    await waitFor(() => expect(mockMutateAsync).toHaveBeenCalled());
    expect(mockMutateAsync).toHaveBeenCalledWith({
      itemId: "i1",
      attrs: { name: "shallots", category_id: "cat-produce" },
    });
  });

  it("renders a 422 validation message inline and stays open", async () => {
    mockMutateAsync.mockRejectedValue({
      type: "validation",
      status: 422,
      message: "substitute name must differ from the original name",
    });
    const onOpenChange = vi.fn();
    const user = userEvent.setup();
    render(<SubstituteItemDialog listId="l1" item={makeItem()} onOpenChange={onOpenChange} />);
    await user.type(screen.getByLabelText("Substitute"), "red onion");
    await user.click(screen.getByRole("button", { name: "Substitute" }));
    expect(
      await screen.findByText("substitute name must differ from the original name"),
    ).toBeInTheDocument();
    expect(onOpenChange).not.toHaveBeenCalledWith(false);
  });
});
