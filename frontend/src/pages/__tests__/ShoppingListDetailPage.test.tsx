import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter } from "react-router-dom";

const mockCheckMutate = vi.fn();
const mockUncheckMutate = vi.fn();
const mockUseShoppingList = vi.fn();
const mockRemoveSubMutate = vi.fn();

vi.mock("react-router-dom", async () => {
  const actual = await vi.importActual<typeof import("react-router-dom")>("react-router-dom");
  return { ...actual, useParams: () => ({ id: "list-1" }), useNavigate: () => vi.fn() };
});

vi.mock("@/lib/hooks/api/use-shopping", () => ({
  useShoppingList: () => mockUseShoppingList(),
  useAddShoppingItem: () => ({ mutate: vi.fn() }),
  useRemoveShoppingItem: () => ({ mutate: vi.fn() }),
  useCheckShoppingItem: () => ({ mutate: mockCheckMutate }),
  useUncheckAllItems: () => ({ mutate: mockUncheckMutate }),
  useArchiveShoppingList: () => ({ mutate: vi.fn(), isPending: false }),
  useUnarchiveShoppingList: () => ({ mutate: vi.fn() }),
  useDeleteShoppingList: () => ({ mutate: vi.fn() }),
  useImportMealPlan: () => ({ mutate: vi.fn(), isPending: false }),
  useSubstituteShoppingItem: () => ({ mutate: vi.fn(), isPending: false }),
  useRemoveShoppingItemSubstitution: () => ({ mutate: mockRemoveSubMutate }),
}));

vi.mock("@/lib/hooks/api/use-ingredient-categories", () => ({
  useIngredientCategories: () => ({ data: { data: [] } }),
}));

vi.mock("@/lib/hooks/api/use-meals", () => ({
  usePlans: () => ({ data: { data: [] } }),
}));

import { ShoppingListDetailPage, progressPercent } from "../ShoppingListDetailPage";

const ITEMS = [
  {
    id: "i1",
    name: "Milk",
    quantity: null,
    category_name: "Dairy",
    category_sort_order: 1,
    checked: false,
    position: 0,
    is_substituted: false,
    original_name: null,
    original_quantity: null,
  },
  {
    id: "i2",
    name: "Eggs",
    quantity: "12",
    category_name: "Dairy",
    category_sort_order: 1,
    checked: true,
    position: 1,
    is_substituted: false,
    original_name: null,
    original_quantity: null,
  },
  {
    id: "i3",
    name: "shallots",
    quantity: "1 cup",
    category_name: "Dairy",
    category_sort_order: 1,
    checked: true,
    position: 2,
    is_substituted: true,
    original_name: "red onion",
    original_quantity: "1 cup",
  },
];

function mockList(status: "active" | "archived" = "active") {
  return {
    data: {
      data: {
        id: "list-1",
        attributes: {
          name: "Groceries",
          status,
          archived_at: status === "archived" ? "2026-07-01T00:00:00Z" : null,
          items: ITEMS,
        },
      },
    },
    isLoading: false,
  };
}

function renderPage() {
  return render(
    <MemoryRouter>
      <ShoppingListDetailPage />
    </MemoryRouter>,
  );
}

describe("ShoppingListDetailPage — row behavior", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockUseShoppingList.mockReturnValue(mockList("active"));
  });

  it("toggles an item's checked state when a shopping-mode row is tapped", async () => {
    renderPage();
    await userEvent.click(screen.getByText("Start Shopping"));
    await userEvent.click(screen.getByText("Milk"));
    expect(mockCheckMutate).toHaveBeenCalledWith({ itemId: "i1", checked: true });
  });

  it("exposes shopping-mode rows as checkboxes with checked state", async () => {
    renderPage();
    await userEvent.click(screen.getByText("Start Shopping"));
    expect(screen.getByRole("checkbox", { name: /Milk/ })).toHaveAttribute("aria-checked", "false");
    expect(screen.getByRole("checkbox", { name: /Eggs/ })).toHaveAttribute("aria-checked", "true");
  });

  it("keeps shopping-mode rows at least 64px tall on touch devices", async () => {
    renderPage();
    await userEvent.click(screen.getByText("Start Shopping"));
    const row = screen.getByRole("checkbox", { name: /Milk/ });
    expect(row).toHaveClass("min-h-16");
    expect(row.className).not.toMatch(/coarse:min-h/);
  });

  it("toggles a row from the keyboard", async () => {
    renderPage();
    await userEvent.click(screen.getByText("Start Shopping"));
    await userEvent.tab();
    screen.getByRole("checkbox", { name: /Milk/ }).focus();
    await userEvent.keyboard("{Enter}");
    expect(mockCheckMutate).toHaveBeenCalledWith({ itemId: "i1", checked: true });
  });

  it("gives edit-mode action menus an accessible name", () => {
    renderPage();
    expect(screen.getByRole("button", { name: "Actions for Milk" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Back to lists" })).toBeInTheDocument();
  });

  it("does not toggle items in the archived read-only view", async () => {
    mockUseShoppingList.mockReturnValue(mockList("archived"));
    renderPage();
    await userEvent.click(screen.getByText("Milk"));
    expect(mockCheckMutate).not.toHaveBeenCalled();
  });
});

describe("ShoppingListDetailPage — substitution", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockUseShoppingList.mockReturnValue(mockList("active"));
    window.HTMLElement.prototype.hasPointerCapture = vi.fn();
    window.HTMLElement.prototype.setPointerCapture = vi.fn();
    window.HTMLElement.prototype.releasePointerCapture = vi.fn();
    window.HTMLElement.prototype.scrollIntoView = vi.fn();
  });

  it('renders "for: red onion · 1 cup" and the Substituted indicator on a checked substituted item', () => {
    renderPage();
    const forLine = screen.getByText(/for: red onion · 1 cup/);
    expect(forLine).toBeInTheDocument();
    expect(forLine).not.toHaveClass("line-through");
    expect(screen.getByLabelText("Substituted")).toBeInTheDocument();
  });

  it("offers Remove substitution only for substituted items and calls the mutation", async () => {
    renderPage();
    await userEvent.click(screen.getByRole("button", { name: "Actions for shallots" }));
    await userEvent.click(await screen.findByRole("menuitem", { name: /Remove substitution/ }));
    expect(mockRemoveSubMutate).toHaveBeenCalledWith("i3");

    await userEvent.click(screen.getByRole("button", { name: "Actions for Milk" }));
    await screen.findByRole("menuitem", { name: /Delete/ });
    expect(screen.queryByRole("menuitem", { name: /Remove substitution/ })).not.toBeInTheDocument();
  });

  it("opens the substitute dialog from the actions menu", async () => {
    renderPage();
    await userEvent.click(screen.getByRole("button", { name: "Actions for Milk" }));
    await userEvent.click(await screen.findByRole("menuitem", { name: /Substitute/ }));
    expect(await screen.findByText("Substitute item")).toBeVisible();
  });

  it("renders the actions menu in shopping mode without nesting it inside the checkbox", async () => {
    renderPage();
    await userEvent.click(screen.getByText("Start Shopping"));
    expect(screen.getByRole("button", { name: "Actions for Milk" })).toBeInTheDocument();
    expect(within(screen.getByRole("checkbox", { name: /Milk/ })).queryByRole("button")).toBeNull();
  });

  it("hides item actions on archived lists", () => {
    mockUseShoppingList.mockReturnValue(mockList("archived"));
    renderPage();
    expect(screen.queryByRole("button", { name: /Actions for/ })).toBeNull();
  });
});

describe("ShoppingListDetailPage — sticky mobile progress header", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockUseShoppingList.mockReturnValue(mockList("active"));
  });

  it("does not render the mobile progress header outside shopping mode", () => {
    renderPage();
    expect(screen.queryByTestId("mobile-shopping-progress")).not.toBeInTheDocument();
  });

  it("renders the sticky progress header with count and Back to Edit in shopping mode", async () => {
    renderPage();
    await userEvent.click(screen.getByText("Start Shopping"));
    const header = screen.getByTestId("mobile-shopping-progress");
    expect(within(header).getByText("2 of 3 items")).toBeInTheDocument();
    expect(within(header).getByText("Back to Edit")).toBeInTheDocument();
  });

  it("does not render the mobile progress header in the archived view", () => {
    mockUseShoppingList.mockReturnValue(mockList("archived"));
    renderPage();
    expect(screen.queryByTestId("mobile-shopping-progress")).not.toBeInTheDocument();
  });
});

describe("ShoppingListDetailPage — sticky mobile bottom bar", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockUseShoppingList.mockReturnValue(mockList("active"));
  });

  it("does not render the bottom action bar outside shopping mode", () => {
    renderPage();
    expect(screen.queryByTestId("mobile-shopping-actions")).not.toBeInTheDocument();
  });

  it("renders Uncheck All and Finish Shopping in shopping mode", async () => {
    renderPage();
    await userEvent.click(screen.getByText("Start Shopping"));
    const bar = screen.getByTestId("mobile-shopping-actions");
    expect(within(bar).getByText("Uncheck All")).toBeInTheDocument();
    expect(within(bar).getByText("Finish Shopping")).toBeInTheDocument();
  });

  it("calls the uncheck mutation when mobile Uncheck All is tapped", async () => {
    renderPage();
    await userEvent.click(screen.getByText("Start Shopping"));
    const bar = screen.getByTestId("mobile-shopping-actions");
    await userEvent.click(within(bar).getByText("Uncheck All"));
    expect(mockUncheckMutate).toHaveBeenCalled();
  });

  it("opens the finish-confirmation dialog when mobile Finish Shopping is tapped", async () => {
    renderPage();
    await userEvent.click(screen.getByText("Start Shopping"));
    const bar = screen.getByTestId("mobile-shopping-actions");
    await userEvent.click(within(bar).getByText("Finish Shopping"));
    expect(screen.getByText("Finish Shopping?")).toBeInTheDocument();
  });

  it("does not render the bottom action bar in the archived view", () => {
    mockUseShoppingList.mockReturnValue(mockList("archived"));
    renderPage();
    expect(screen.queryByTestId("mobile-shopping-actions")).not.toBeInTheDocument();
  });
});

describe("progressPercent", () => {
  it("returns 0 when total is 0 (no divide-by-zero)", () => {
    expect(progressPercent(0, 0)).toBe(0);
  });
  it("returns 0 when nothing is checked", () => {
    expect(progressPercent(0, 4)).toBe(0);
  });
  it("returns 50 at the halfway point", () => {
    expect(progressPercent(2, 4)).toBe(50);
  });
  it("returns 100 when everything is checked", () => {
    expect(progressPercent(4, 4)).toBe(100);
  });
  it("clamps to 100 when checked exceeds total", () => {
    expect(progressPercent(5, 4)).toBe(100);
  });
});
