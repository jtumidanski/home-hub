import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import { apiKeysService } from "@/services/api/api-keys";
import { getErrorMessage } from "@/lib/api/errors";
import type { CreateApiKeyInput } from "@/types/models/api-key";

// --- Key factory ---

// Pattern C (tenant-agnostic): a user's keys span tenants, so the list is keyed
// by neither tenant nor household.
export const apiKeyKeys = {
  all: ["api-keys"] as const,
  list: () => [...apiKeyKeys.all, "list"] as const,
};

// --- Query hooks ---

export function useApiKeys() {
  return useQuery({
    queryKey: apiKeyKeys.list(),
    queryFn: () => apiKeysService.list(),
    staleTime: 60 * 1000,
    gcTime: 5 * 60 * 1000,
  });
}

// --- Mutation hooks ---

export function useCreateApiKey() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: CreateApiKeyInput) => apiKeysService.create(input),
    // The result carries the full key: do not keep it once nothing observes it.
    gcTime: 0,
    // A retry could create a second key that the user never sees.
    retry: false,
    onSettled: () => {
      qc.invalidateQueries({ queryKey: apiKeyKeys.list() });
    },
  });
}

export function useRevokeApiKey() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => apiKeysService.revoke(id),
    onSettled: () => {
      qc.invalidateQueries({ queryKey: apiKeyKeys.list() });
    },
    onError: (error) => {
      toast.error(getErrorMessage(error, "Failed to revoke API key"));
    },
  });
}
