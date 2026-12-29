import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ApiKey } from "@/types/models/api-key";

const mockUseApiKeys = vi.fn();
const mockRevoke = vi.fn();
const mockRefetch = vi.fn();

vi.mock("@/lib/hooks/api/use-api-keys", () => ({
  useApiKeys: () => mockUseApiKeys(),
  useRevokeApiKey: () => ({ mutate: mockRevoke, isPending: false }),
}));

vi.mock("@/lib/hooks/api/use-households", () => ({
  useHouseholds: () => ({
    data: { data: [{ id: "hh-1", type: "households", attributes: { name: "Main House" } }] },
    isPending: false,
    isError: false,
  }),
}));

vi.mock("../create-api-key-dialog", () => ({
  CreateApiKeyDialog: () => <div role="dialog" aria-label="Create API key" />,
}));

import { ApiKeysSection } from "../api-keys-section";

function key(id: string, attributes: Partial<ApiKey["attributes"]> = {}): ApiKey {
  return {
    id,
    type: "api-keys",
    attributes: {
      name: `Key ${id}`,
      household_id: "hh-1",
      access_level: "read",
      key_prefix: `hh_${id}`,
      status: "active",
      expires_at: "2027-03-01T12:00:00Z",
      last_used_at: "2026-12-20T12:00:00Z",
      revoked_at: null,
      created_at: "2026-12-01T12:00:00Z",
      ...attributes,
    },
  };
}

function loaded(keys: ApiKey[]) {
  mockUseApiKeys.mockReturnValue({ data: { data: keys }, isPending: false, isError: false, refetch: mockRefetch });
}

const row = (name: string) => screen.getByRole("listitem", { name });
const date = (iso: string) => new Date(iso).toLocaleDateString();

describe("ApiKeysSection", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it("shows a skeleton while loading", () => {
    mockUseApiKeys.mockReturnValue({ data: undefined, isPending: true, isError: false, refetch: mockRefetch });
    render(<ApiKeysSection />);
    expect(screen.getByRole("status", { name: "Loading API keys" })).toBeInTheDocument();
  });

  it("shows an empty state", () => {
    loaded([]);
    render(<ApiKeysSection />);
    expect(screen.getByText("No API keys")).toBeInTheDocument();
  });

  it("shows an error with a retry button", async () => {
    mockUseApiKeys.mockReturnValue({ data: undefined, isPending: false, isError: true, refetch: mockRefetch });
    const user = userEvent.setup();
    render(<ApiKeysSection />);
    expect(screen.getByRole("alert")).toHaveTextContent("Failed to load API keys");
    await user.click(screen.getByRole("button", { name: "Retry" }));
    expect(mockRefetch).toHaveBeenCalled();
  });

  it("shows the details of a key", () => {
    loaded([key("a", { access_level: "read_write" })]);
    render(<ApiKeysSection />);
    const item = within(row("Key a"));
    for (const text of [
      "Key a",
      "hh_a",
      "Main House",
      "Read and write",
      date("2026-12-01T12:00:00Z"),
      date("2027-03-01T12:00:00Z"),
      date("2026-12-20T12:00:00Z"),
      "Active",
    ]) {
      expect(item.getByText(text, { exact: false })).toBeInTheDocument();
    }
  });

  it("shows Never and Never used", () => {
    loaded([key("a", { expires_at: null, last_used_at: null })]);
    render(<ApiKeysSection />);
    expect(within(row("Key a")).getByText("Never")).toBeInTheDocument();
    expect(within(row("Key a")).getByText("Never used")).toBeInTheDocument();
  });

  it("labels a household that is not in the list", () => {
    loaded([key("a", { household_id: "hh-other" })]);
    render(<ApiKeysSection />);
    expect(within(row("Key a")).getByText("Another household")).toBeInTheDocument();
  });

  it("offers no revoke button for revoked and expired keys", () => {
    loaded([
      key("a"),
      key("b", { status: "revoked", revoked_at: "2026-12-02T12:00:00Z" }),
      key("c", { status: "expired" }),
    ]);
    render(<ApiKeysSection />);
    expect(screen.getByRole("button", { name: "Revoke Key a" })).toBeInTheDocument();
    expect(within(row("Key b")).getByText("Revoked")).toBeInTheDocument();
    expect(within(row("Key b")).queryByRole("button")).not.toBeInTheDocument();
    expect(within(row("Key c")).getByText("Expired")).toBeInTheDocument();
    expect(within(row("Key c")).queryByRole("button")).not.toBeInTheDocument();
  });

  it("revokes only after confirmation", async () => {
    loaded([key("a")]);
    const user = userEvent.setup();
    render(<ApiKeysSection />);

    await user.click(screen.getByRole("button", { name: "Revoke Key a" }));
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(mockRevoke).not.toHaveBeenCalled();

    await user.click(screen.getByRole("button", { name: "Revoke Key a" }));
    expect(mockRevoke).not.toHaveBeenCalled();
    await user.click(screen.getByRole("button", { name: "Revoke key" }));
    expect(mockRevoke).toHaveBeenCalledWith("a", expect.anything());
  });

  it("opens the create dialog", async () => {
    loaded([]);
    const user = userEvent.setup();
    render(<ApiKeysSection />);
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Create API key" }));
    expect(screen.getByRole("dialog", { name: "Create API key" })).toBeInTheDocument();
  });
});
