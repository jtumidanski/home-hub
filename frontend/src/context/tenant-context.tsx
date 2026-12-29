import { createContext, useCallback, useContext, useEffect, useMemo, type ReactNode } from "react";
import { hashKey, useQueryClient, type QueryClient } from "@tanstack/react-query";
import { useAuth } from "@/components/providers/auth-provider";
import { api } from "@/lib/api/client";
import { accountService } from "@/services/api/account";
import { contextKeys } from "@/lib/hooks/api/use-context";
import type { Tenant, TenantAttributes } from "@/types/models/tenant";
import type { Household, HouseholdAttributes } from "@/types/models/household";

interface TenantContextValue {
  tenant: Tenant | null;
  household: Household | null;
  setActiveHousehold: (householdId: string) => Promise<void>;
}

const TenantContext = createContext<TenantContextValue | undefined>(undefined);

interface IncludedResource {
  type: string;
  id: string;
  attributes: Record<string, unknown>;
}

interface ContextQueryData {
  data?: {
    relationships?: {
      tenant?: { data?: { id: string } | null };
      activeHousehold?: { data?: { id: string } | null };
    };
  };
  included?: IncludedResource[];
}

function isTenant(resource: IncludedResource): resource is IncludedResource & Tenant {
  const attrs = resource.attributes;
  return (
    resource.type === "tenants" &&
    typeof attrs.name === "string" &&
    typeof attrs.createdAt === "string" &&
    typeof attrs.updatedAt === "string"
  );
}

function isHousehold(resource: IncludedResource): resource is IncludedResource & Household {
  const attrs = resource.attributes;
  return (
    resource.type === "households" &&
    typeof attrs.name === "string" &&
    typeof attrs.timezone === "string" &&
    (attrs.units === "imperial" || attrs.units === "metric") &&
    typeof attrs.createdAt === "string" &&
    typeof attrs.updatedAt === "string"
  );
}

function getContextData(queryClient: QueryClient): ContextQueryData | undefined {
  return queryClient.getQueryData(contextKeys.current()) as ContextQueryData | undefined;
}

function getIncludedResources(queryClient: QueryClient): IncludedResource[] {
  return getContextData(queryClient)?.included ?? [];
}

function getActiveContext(queryClient: QueryClient): string {
  const relationships = getContextData(queryClient)?.data?.relationships;
  return `${relationships?.tenant?.data?.id ?? ""}:${relationships?.activeHousehold?.data?.id ?? ""}`;
}

/**
 * Refetches the context after the backend denied it. If the active tenant or
 * household moved, everything else cached belongs to the old one and is dropped.
 * A failed refetch keeps the previous data, so nothing is removed.
 */
async function recoverContext(queryClient: QueryClient): Promise<void> {
  const before = getActiveContext(queryClient);
  await queryClient.refetchQueries({ queryKey: contextKeys.current() });
  if (getActiveContext(queryClient) === before) return;

  api.clearCache();
  // This must follow the refetch without yielding to a render: removing a query
  // that is fetching leaves its mounted observer pending until it rerenders.
  const contextHash = hashKey(contextKeys.current());
  queryClient.removeQueries({ predicate: (query) => query.queryHash !== contextHash });
}

export function TenantProvider({ children }: { children: ReactNode }) {
  const { appContext } = useAuth();
  const queryClient = useQueryClient();

  const tenantId = appContext?.relationships?.tenant?.data?.id ?? null;
  const householdId = appContext?.relationships?.activeHousehold?.data?.id ?? null;
  const preferenceId = appContext?.relationships?.preference?.data?.id ?? null;

  const tenant: Tenant | null = useMemo(() => {
    if (!tenantId) return null;
    const included = getIncludedResources(queryClient);
    const tenantResource = included.find((r) => r.type === "tenants" && r.id === tenantId);
    if (tenantResource && isTenant(tenantResource)) {
      return { id: tenantResource.id, type: tenantResource.type, attributes: tenantResource.attributes as TenantAttributes };
    }
    return { id: tenantId, type: "tenants" as const, attributes: { name: "", createdAt: "", updatedAt: "" } };
  }, [tenantId, queryClient]);

  const household: Household | null = useMemo(() => {
    if (!householdId) return null;
    const included = getIncludedResources(queryClient);
    const householdResource = included.find((r) => r.type === "households" && r.id === householdId);
    if (householdResource && isHousehold(householdResource)) {
      return { id: householdResource.id, type: householdResource.type, attributes: householdResource.attributes as HouseholdAttributes };
    }
    return { id: householdId, type: "households" as const, attributes: { name: "", timezone: "", units: "imperial" as const, latitude: null, longitude: null, locationName: null, createdAt: "", updatedAt: "" } };
  }, [householdId, queryClient]);

  useEffect(() => {
    if (tenant) {
      localStorage.setItem("activeTenantId", tenant.id);
    }
  }, [tenant]);

  useEffect(() => {
    if (household) {
      localStorage.setItem("activeHouseholdId", household.id);
    }
  }, [household]);

  useEffect(() => api.onContextForbidden(() => recoverContext(queryClient)), [queryClient]);

  const setActiveHousehold = useCallback(
    async (newHouseholdId: string) => {
      if (!tenant || !preferenceId) return;
      await accountService.setActiveHousehold(tenant, preferenceId, newHouseholdId);
      await queryClient.invalidateQueries({ queryKey: contextKeys.current() });
    },
    [tenant, preferenceId, queryClient],
  );

  // Synchronize API client headers before children render so that queries
  // triggered by the new context value already carry the correct headers.
  // These are simple property setters (no DOM side-effects), safe during render.
  if (tenant) {
    api.setTenant(tenant);
  } else {
    api.clearTenant();
  }
  if (household) {
    api.setHousehold(household);
  } else {
    api.clearHousehold();
  }

  return (
    <TenantContext.Provider value={{ tenant, household, setActiveHousehold }}>
      {children}
    </TenantContext.Provider>
  );
}

export function useTenant() {
  const context = useContext(TenantContext);
  if (!context) {
    throw new Error("useTenant must be used within TenantProvider");
  }
  return context;
}
