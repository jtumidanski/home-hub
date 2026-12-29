// Integration tests: real providers, hooks, services and API client; only fetch is mocked.
import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { render, screen, waitFor, act } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider, useQuery } from "@tanstack/react-query";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import type { ReactNode } from "react";

vi.mock("sonner", () => ({
  toast: { success: vi.fn(), error: vi.fn() },
}));

import { api } from "@/lib/api/client";
import { shouldRetryQuery } from "@/lib/api/errors";
import { AuthProvider } from "@/components/providers/auth-provider";
import { ProtectedRoute } from "@/components/features/navigation/protected-route";
import { TenantProvider, useTenant } from "@/context/tenant-context";
import { useAcceptInvitation } from "@/lib/hooks/api/use-invitations";
import { OnboardingPage } from "@/pages/OnboardingPage";

interface Recorded {
  method: string;
  path: string;
  tenant: string | undefined;
  household: string | undefined;
}

const backend = {
  tenant: null as string | null,
  household: null as string | null,
  requests: [] as Recorded[],
  // Answers the held /slow request of household A.
  releaseSlow: null as (() => void) | null,
};

const originalFetch = globalThis.fetch;

function json(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), { status });
}

function contextBody() {
  const { tenant, household } = backend;
  return {
    data: {
      id: "current",
      type: "contexts",
      attributes: {},
      relationships: {
        ...(tenant ? { tenant: { data: { id: tenant, type: "tenants" } } } : {}),
        ...(household ? { activeHousehold: { data: { id: household, type: "households" } } } : {}),
        preference: { data: { id: "pref-1", type: "preferences" } },
      },
    },
  };
}

async function fakeFetch(url: string, init?: RequestInit): Promise<Response> {
  const path = url.replace("/api/v1", "").split("?")[0]!;
  const method = init?.method ?? "GET";
  const headers = (init?.headers ?? {}) as Record<string, string>;
  const request = { method, path, tenant: headers["X-Tenant-ID"], household: headers["X-Household-ID"] };
  backend.requests.push(request);

  if (path === "/users/me") return json({ data: { id: "user-1", type: "users", attributes: { displayName: "Pat" } } });
  if (path === "/contexts/current") return json(contextBody());
  if (path === "/invitations/mine") return json({ data: [] });
  if (path === "/tenants") {
    backend.tenant = "tenant-new";
    return json({ data: { id: "tenant-new", type: "tenants", attributes: { name: "Home" } } });
  }
  if (path === "/households") {
    backend.household = "household-new";
    return json({ data: { id: "household-new", type: "households", attributes: {} } });
  }
  if (path === "/invitations/inv-1/accept") {
    backend.household = "household-invited";
    return json({ data: {} });
  }
  if (path === "/preferences/pref-1") {
    const body = JSON.parse(init!.body as string);
    backend.household = body.data.relationships.activeHousehold.data.id;
    return json({ data: {} });
  }
  // Accepted while the caller still had access, answered only when released.
  if (path === "/slow" && request.household === "household-a") {
    return new Promise((resolve) => {
      backend.releaseSlow = () => resolve(json({ owner: request.household }));
    });
  }
  if (request.household !== backend.household) {
    return json({ errors: [{ code: "context_forbidden", detail: "denied" }] }, 403);
  }
  return json({ owner: request.household });
}

function makeQueryClient() {
  return new QueryClient({
    defaultOptions: { queries: { retry: shouldRetryQuery, staleTime: 5 * 60 * 1000 } },
  });
}

function Providers({ client, children }: { client: QueryClient; children: ReactNode }) {
  return (
    <QueryClientProvider client={client}>
      <AuthProvider>
        <TenantProvider>
          <MemoryRouter initialEntries={["/app"]}>{children}</MemoryRouter>
        </TenantProvider>
      </AuthProvider>
    </QueryClientProvider>
  );
}

function HouseholdKeyed() {
  const { household } = useTenant();
  const query = useQuery({
    queryKey: ["keyed", household?.id],
    queryFn: () => api.get<{ owner: string }>("/keyed", { cache: { ttl: 60_000 } }),
    enabled: !!household,
  });
  return <div data-testid="keyed">{query.data?.owner ?? "none"}</div>;
}

function TenantKeyed() {
  const { tenant, household } = useTenant();
  const query = useQuery({
    queryKey: ["unkeyed", tenant?.id],
    queryFn: () => api.get<{ owner: string }>("/unkeyed", { cache: { ttl: 60_000 } }),
    enabled: !!household,
  });
  return <div data-testid="unkeyed">{query.data?.owner ?? "none"}</div>;
}

// Keyed without the household, so recovery removes the query it is waiting on.
function SlowConsumer() {
  const { tenant, household } = useTenant();
  const query = useQuery({
    queryKey: ["slow", tenant?.id],
    queryFn: () => api.get<{ owner: string }>("/slow", { cache: { ttl: 60_000 } }),
    enabled: !!household,
  });
  return <div data-testid="slow">{query.data?.owner ?? "none"}</div>;
}

function Actions() {
  const { setActiveHousehold } = useTenant();
  const accept = useAcceptInvitation();
  return (
    <>
      <button onClick={() => accept.mutate("inv-1")}>accept</button>
      <button onClick={() => void setActiveHousehold("household-b")}>switch</button>
    </>
  );
}

function expectShows(owner: string) {
  return waitFor(() => {
    expect(screen.getByTestId("keyed")).toHaveTextContent(owner);
    expect(screen.getByTestId("unkeyed")).toHaveTextContent(owner);
  });
}

describe("household context", () => {
  beforeEach(() => {
    backend.tenant = "tenant-1";
    backend.household = "household-a";
    backend.requests = [];
    backend.releaseSlow = null;
    api.clearTenant();
    api.clearCache();
    api.clearPendingRequests();
    globalThis.fetch = vi.fn(fakeFetch) as unknown as typeof fetch;
  });

  afterEach(() => {
    globalThis.fetch = originalFetch;
  });

  it("moves mounted consumers to the new household after access is lost", async () => {
    const client = makeQueryClient();
    const login = vi.fn();
    render(
      <Providers client={client}>
        <HouseholdKeyed />
        <TenantKeyed />
        <Routes>
          <Route path="/app" element={<ProtectedRoute><div>protected</div></ProtectedRoute>} />
          <Route path="/login" element={<LoginSpy onRender={login} />} />
        </Routes>
      </Providers>,
    );
    await expectShows("household-a");

    backend.household = "household-b";
    await act(async () => {
      await expect(api.get("/trigger")).rejects.toMatchObject({ code: "context_forbidden" });
    });

    await expectShows("household-b");
    await screen.findByText("protected");
    expect(login).not.toHaveBeenCalled();
    const cached = client.getQueryCache().getAll();
    expect(JSON.stringify(cached.map((q) => [q.queryKey, q.state.data]))).not.toContain("household-a");
  });

  it("recovers a consumer whose query is in flight when access is lost", async () => {
    const client = makeQueryClient();
    render(
      <Providers client={client}>
        <HouseholdKeyed />
        <SlowConsumer />
      </Providers>,
    );
    await waitFor(() => expect(screen.getByTestId("keyed")).toHaveTextContent("household-a"));
    await waitFor(() => expect(backend.releaseSlow).not.toBeNull());
    expect(screen.getByTestId("slow")).toHaveTextContent("none");

    backend.household = "household-b";
    await act(async () => {
      await expect(api.get("/trigger")).rejects.toMatchObject({ code: "context_forbidden" });
    });
    await waitFor(() => expect(screen.getByTestId("slow")).toHaveTextContent("household-b"));

    await act(async () => {
      backend.releaseSlow!();
      await new Promise((resolve) => setTimeout(resolve, 0));
    });

    expect(screen.getByTestId("slow")).toHaveTextContent("household-b");
    const cached = client.getQueryCache().getAll();
    expect(JSON.stringify(cached.map((q) => [q.queryKey, q.state.data]))).not.toContain("household-a");
  });

  it.each([
    ["accept", "household-invited"],
    ["switch", "household-b"],
  ])("refetches the context on %s and sends the new household", async (action, expected) => {
    const user = userEvent.setup();
    render(
      <Providers client={makeQueryClient()}>
        <HouseholdKeyed />
        <TenantKeyed />
        <Actions />
      </Providers>,
    );
    await expectShows("household-a");
    backend.requests = [];

    await user.click(screen.getByRole("button", { name: action }));

    await waitFor(() => expect(screen.getByTestId("keyed")).toHaveTextContent(expected));
    expect(backend.requests.filter((r) => r.path === "/contexts/current")).toHaveLength(1);
    expect(backend.requests.find((r) => r.path === "/keyed")).toMatchObject({
      tenant: "tenant-1",
      household: expected,
    });
  });

  it("onboards by creating a tenant and then a household with only the tenant header", async () => {
    const user = userEvent.setup();
    backend.tenant = null;
    backend.household = null;
    // A stale household header from an earlier session must not survive.
    api.setHousehold({ id: "household-stale" });
    render(
      <Providers client={makeQueryClient()}>
        <OnboardingPage />
      </Providers>,
    );

    await user.type(await screen.findByLabelText("Account Name"), "Home");
    await user.click(screen.getByRole("button", { name: /continue/i }));
    await user.click(await screen.findByRole("button", { name: /get started/i }));

    await waitFor(() => expect(backend.requests.some((r) => r.path === "/households")).toBe(true));
    expect(backend.requests.find((r) => r.path === "/households")).toMatchObject({
      method: "POST",
      tenant: "tenant-new",
      household: undefined,
    });
  });
});

function LoginSpy({ onRender }: { onRender: () => void }) {
  onRender();
  return null;
}
