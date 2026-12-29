import { z } from "zod";

export const createApiKeySchema = z.object({
  name: z
    .string()
    .trim()
    .min(1, "Name is required")
    .max(100, "Name must be 100 characters or fewer"),
  householdId: z.string().min(1, "Choose a household"),
  accessLevel: z.enum(["read", "read_write"]),
  expiresInDays: z.union([z.literal(30), z.literal(90), z.literal(365), z.null()]),
});

export type CreateApiKeyFormData = z.infer<typeof createApiKeySchema>;

export function createApiKeyDefaults(householdId: string): CreateApiKeyFormData {
  return { name: "", householdId, accessLevel: "read", expiresInDays: 90 };
}
