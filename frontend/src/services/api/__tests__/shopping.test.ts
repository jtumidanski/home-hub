import { describe, it, expect, vi, beforeEach } from "vitest";

vi.mock("@/lib/api/client", () => ({
  api: {
    setTenant: vi.fn(),
    clearHousehold: vi.fn(),
    post: vi.fn().mockResolvedValue({ data: {} }),
    delete: vi.fn().mockResolvedValue(undefined),
  },
}));

const tenant = { id: "tenant-1", type: "tenants" as const, attributes: { name: "T", createdAt: "", updatedAt: "" } };

describe("shoppingService substitution", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it("substituteItem posts the substitution envelope", async () => {
    const { api } = await import("@/lib/api/client");
    const { shoppingService } = await import("../shopping");
    await shoppingService.substituteItem(tenant, "l1", "i1", { name: "shallots", category_id: "c1" });
    expect(api.post).toHaveBeenCalledWith("/shopping/lists/l1/items/i1/substitution", {
      data: { type: "shopping-item-substitutions", attributes: { name: "shallots", category_id: "c1" } },
    });
  });

  it("removeSubstitution issues a DELETE to the substitution URL", async () => {
    const { api } = await import("@/lib/api/client");
    const { shoppingService } = await import("../shopping");
    await shoppingService.removeSubstitution(tenant, "l1", "i1");
    expect((api.delete as ReturnType<typeof vi.fn>).mock.calls[0]![0]).toBe("/shopping/lists/l1/items/i1/substitution");
  });
});
