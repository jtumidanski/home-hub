import { z } from "zod";

export const shoppingListNameSchema = z.object({
  name: z.string().trim().min(1, "Name is required").max(100, "Name must be 100 characters or fewer"),
});

export type ShoppingListNameFormData = z.infer<typeof shoppingListNameSchema>;

export const shoppingItemSubstituteSchema = z.object({
  name: z.string().trim().min(1, "Name is required").max(255, "Name must be 255 characters or fewer"),
  category_id: z.string().optional(),
});

export type ShoppingItemSubstituteFormData = z.infer<typeof shoppingItemSubstituteSchema>;
