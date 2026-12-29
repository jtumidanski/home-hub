import { api } from "@/lib/api/client";
import type { ApiListResponse, ApiResponse } from "@/types/api/responses";
import type { ApiKey, CreateApiKeyInput, CreatedApiKey } from "@/types/models/api-key";

class ApiKeysService {
  list() {
    return api.get<ApiListResponse<ApiKey>>("/auth/api-keys");
  }

  create(input: CreateApiKeyInput) {
    return api.post<ApiResponse<CreatedApiKey>>("/auth/api-keys", {
      data: {
        type: "api-keys",
        attributes: {
          name: input.name,
          household_id: input.householdId,
          access_level: input.accessLevel,
          // Sent even when null: an omitted field means 90 days.
          expires_in_days: input.expiresInDays,
        },
      },
    });
  }

  revoke(id: string) {
    return api.delete(`/auth/api-keys/${id}`);
  }
}

export const apiKeysService = new ApiKeysService();
