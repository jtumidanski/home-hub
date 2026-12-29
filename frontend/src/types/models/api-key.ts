export type ApiKeyAccessLevel = "read" | "read_write";
export type ApiKeyStatus = "active" | "expired" | "revoked";

export interface ApiKeyAttributes {
  name: string;
  household_id: string;
  access_level: ApiKeyAccessLevel;
  key_prefix: string;
  status: ApiKeyStatus;
  expires_at: string | null;
  last_used_at: string | null;
  revoked_at: string | null;
  created_at: string;
}

export interface ApiKey {
  id: string;
  type: "api-keys";
  attributes: ApiKeyAttributes;
}

/** The create response, the only place the full key ever appears. */
export interface CreatedApiKey extends Omit<ApiKey, "attributes"> {
  attributes: ApiKeyAttributes & { key: string };
}

export interface CreateApiKeyInput {
  name: string;
  householdId: string;
  accessLevel: ApiKeyAccessLevel;
  /** `null` means the key never expires. */
  expiresInDays: 30 | 90 | 365 | null;
}

// --- Label maps ---

export const apiKeyAccessLevelLabelMap: Record<ApiKeyAccessLevel, string> = {
  read: "Read only",
  read_write: "Read and write",
};

export const apiKeyStatusLabelMap: Record<ApiKeyStatus, string> = {
  active: "Active",
  expired: "Expired",
  revoked: "Revoked",
};

// --- Helpers ---

export function buildSetupCommand(origin: string, key: string): string {
  return `claude mcp add --transport http home-hub ${origin}/mcp --header "Authorization: Bearer ${key}"`;
}
