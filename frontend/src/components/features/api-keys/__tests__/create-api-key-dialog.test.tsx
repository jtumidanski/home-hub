import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent, { type UserEvent } from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import type { ReactNode } from "react";

const mockUseTenant = vi.fn();
const mockUseHouseholds = vi.fn();

vi.mock("@/context/tenant-context", () => ({ useTenant: () => mockUseTenant() }));
vi.mock("@/lib/hooks/api/use-households", () => ({ useHouseholds: () => mockUseHouseholds() }));
vi.mock("sonner", () => ({ toast: { success: vi.fn(), error: vi.fn() } }));

import { toast } from "sonner";
import { api } from "@/lib/api/client";
import { CreateApiKeyDialog } from "../create-api-key-dialog";
import { ApiKeysSection } from "../api-keys-section";

const SECRET = `hh_${"5ec7e7".repeat(10)}beef`;
const COMMAND = `claude mcp add --transport http home-hub ${window.location.origin}/mcp --header "Authorization: Bearer ${SECRET}"`;

const households = [
  { id: "hh-1", type: "households", attributes: { name: "Main House" } },
  { id: "hh-2", type: "households", attributes: { name: "Cabin" } },
];

const fetchMock = vi.fn();
let createResponse: () => Promise<Response>;

function json(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), { status });
}

function posts() {
  return fetchMock.mock.calls.filter(([, init]) => (init as RequestInit).method === "POST");
}

function postedAttributes() {
  return JSON.parse((posts()[0]![1] as RequestInit).body as string).data.attributes;
}

let queryClient: QueryClient;

function wrapper({ children }: { children: ReactNode }) {
  return <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>;
}

function renderDialog(onOpenChange = vi.fn()) {
  const view = render(<CreateApiKeyDialog open onOpenChange={onOpenChange} />, { wrapper });
  return { ...view, onOpenChange };
}

async function submit(user: UserEvent, name = "Laptop") {
  await user.type(screen.getByRole("textbox", { name: "Name" }), name);
  await user.click(screen.getByRole("button", { name: "Create key" }));
}

async function createKey(user: UserEvent) {
  await submit(user);
  await screen.findByText("You won't be able to see this key again.");
}

describe("CreateApiKeyDialog", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    // Identical in-flight POSTs are shared by the client; do not inherit one.
    api.clearPendingRequests();
    localStorage.clear();
    sessionStorage.clear();
    // Matches the app's default of one mutation retry.
    queryClient = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: 1, retryDelay: 0 } } });
    mockUseTenant.mockReturnValue({ tenant: { id: "t-1" }, household: households[0] });
    mockUseHouseholds.mockReturnValue({ data: { data: households }, isPending: false, isError: false });
    createResponse = () =>
      Promise.resolve(json({ data: { id: "k-1", type: "api-keys", attributes: { name: "Laptop", key: SECRET } } }, 201));
    fetchMock.mockImplementation((_url: string, init: RequestInit) =>
      init.method === "POST" ? createResponse() : Promise.resolve(json({ data: [] })),
    );
    vi.stubGlobal("fetch", fetchMock);
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("submits the defaults: active household, read-only, 90 days", async () => {
    const user = userEvent.setup();
    renderDialog();
    expect(screen.getByRole("radio", { name: "Read only" })).toBeChecked();
    await createKey(user);
    expect(postedAttributes()).toEqual({
      name: "Laptop",
      household_id: "hh-1",
      access_level: "read",
      expires_in_days: 90,
    });
  });

  it("warns when read and write is chosen", async () => {
    const user = userEvent.setup();
    renderDialog();
    const warning = "The agent will be able to permanently delete and merge data.";
    expect(screen.queryByText(warning)).not.toBeInTheDocument();
    await user.click(screen.getByRole("radio", { name: "Read and write" }));
    expect(screen.getByText(warning)).toBeInTheDocument();
  });

  it("sends expires_in_days null for Never", async () => {
    const user = userEvent.setup();
    renderDialog();
    await user.click(screen.getByRole("combobox", { name: "Expires" }));
    await user.click(await screen.findByRole("option", { name: "Never" }));
    await createKey(user);
    expect(postedAttributes()).toHaveProperty("expires_in_days", null);
  });

  it("does not submit a household that is not in the list", async () => {
    mockUseTenant.mockReturnValue({ tenant: { id: "t-1" }, household: { id: "hh-gone" } });
    const user = userEvent.setup();
    renderDialog();
    await submit(user);
    expect(await screen.findByText("Choose a household")).toBeInTheDocument();
    expect(posts()).toHaveLength(0);
  });

  it("cannot submit while households are loading", () => {
    mockUseHouseholds.mockReturnValue({ data: undefined, isPending: true, isError: false });
    renderDialog();
    expect(screen.getByRole("button", { name: "Create key" })).toBeDisabled();
  });

  it.each([
    [409, "conflict", "You already have 20 active API keys."],
    [400, "bad_request", "name is too long"],
  ])("shows the server message for %i once and keeps the form", async (status, code, detail) => {
    createResponse = () => Promise.resolve(json({ errors: [{ status: String(status), code, title: "Error", detail }] }, status));
    const user = userEvent.setup();
    const { onOpenChange } = renderDialog();
    await submit(user);
    expect(await screen.findByRole("alert")).toHaveTextContent(detail);
    expect(screen.getByRole("textbox", { name: "Name" })).toHaveValue("Laptop");
    expect(onOpenChange).not.toHaveBeenCalled();
    expect(toast.error).not.toHaveBeenCalled();
  });

  it("sends exactly one POST when the create fails with a network error", async () => {
    createResponse = () => Promise.reject(new TypeError("Failed to fetch"));
    const user = userEvent.setup();
    renderDialog();
    await submit(user);
    expect(await screen.findByRole("alert")).toHaveTextContent("Failed to create API key");
    await new Promise((resolve) => setTimeout(resolve, 50));
    expect(posts()).toHaveLength(1);
  });

  it("does not close while the request is pending", async () => {
    createResponse = () => new Promise(() => {});
    const user = userEvent.setup();
    const { onOpenChange } = renderDialog();
    await submit(user);
    await waitFor(() => expect(posts()).toHaveLength(1));
    await user.keyboard("{Escape}");
    expect(screen.queryByRole("button", { name: "Close" })).not.toBeInTheDocument();
    expect(onOpenChange).not.toHaveBeenCalled();
  });

  it("closes on Escape from the form", async () => {
    const user = userEvent.setup();
    const { onOpenChange } = renderDialog();
    await user.keyboard("{Escape}");
    expect(onOpenChange).toHaveBeenCalledWith(false);
  });

  it("shows the key and setup command, and closes only from Done", async () => {
    const user = userEvent.setup();
    const { onOpenChange } = renderDialog();
    await createKey(user);
    expect(screen.getByText(SECRET)).toBeInTheDocument();
    expect(screen.getByText(COMMAND)).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Close" })).not.toBeInTheDocument();

    await user.keyboard("{Escape}");
    await user.click(document.querySelector('[data-slot="dialog-overlay"]')!);
    expect(onOpenChange).not.toHaveBeenCalled();
    expect(screen.getByText(SECRET)).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Done" }));
    expect(onOpenChange).toHaveBeenCalledWith(false);
  });

  it("copies the key and the setup command", async () => {
    const user = userEvent.setup();
    renderDialog();
    await createKey(user);
    await user.click(screen.getByRole("button", { name: "Copy API key" }));
    expect(await navigator.clipboard.readText()).toBe(SECRET);
    await user.click(screen.getByRole("button", { name: "Copy setup command" }));
    expect(await navigator.clipboard.readText()).toBe(COMMAND);
  });

  it.each([
    ["missing", undefined],
    ["rejecting", { writeText: () => Promise.reject(new Error("denied")) }],
  ])("says when copying fails because the clipboard is %s", async (_label, clipboard) => {
    const user = userEvent.setup();
    renderDialog();
    await createKey(user);
    Object.defineProperty(navigator, "clipboard", { value: clipboard, configurable: true });
    await user.click(screen.getByRole("button", { name: "Copy API key" }));
    expect(await screen.findByText(/copying failed/i)).toBeInTheDocument();
    expect(screen.getByText(SECRET)).toBeInTheDocument();
  });

  it("starts with a clean form when reopened", async () => {
    const user = userEvent.setup();
    const onOpenChange = vi.fn();
    const { rerender } = renderDialog(onOpenChange);
    await createKey(user);
    await user.click(screen.getByRole("button", { name: "Done" }));
    rerender(<CreateApiKeyDialog open={false} onOpenChange={onOpenChange} />);
    rerender(<CreateApiKeyDialog open onOpenChange={onOpenChange} />);
    expect(screen.getByRole("textbox", { name: "Name" })).toHaveValue("");
    expect(screen.queryByText(SECRET)).not.toBeInTheDocument();
  });

  function retained() {
    return JSON.stringify([
      queryClient.getQueryCache().getAll().map((query) => [query.queryKey, query.state]),
      queryClient.getMutationCache().getAll().map((mutation) => mutation.state),
      { ...localStorage },
      { ...sessionStorage },
      document.body.innerHTML,
    ]);
  }

  it("TestKeyIsNotRetained", async () => {
    const user = userEvent.setup();
    render(<ApiKeysSection />, { wrapper });
    await user.click(screen.getByRole("button", { name: "Create API key" }));
    await createKey(user);
    expect(screen.getByText(SECRET)).toBeInTheDocument();
    expect(retained()).toContain(SECRET);

    await user.click(screen.getByRole("button", { name: "Done" }));

    await waitFor(() => expect(queryClient.getMutationCache().getAll()).toHaveLength(0));
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(queryClient.getQueryCache().getAll()).not.toHaveLength(0);
    expect(retained()).not.toContain(SECRET);
  });

  it("drops the key when unmounted on the key step", async () => {
    const user = userEvent.setup();
    const { unmount } = renderDialog();
    await createKey(user);
    unmount();
    await waitFor(() => expect(queryClient.getMutationCache().getAll()).toHaveLength(0));
    expect(retained()).not.toContain(SECRET);
  });
});
