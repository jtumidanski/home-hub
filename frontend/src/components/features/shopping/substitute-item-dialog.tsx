import { useEffect } from "react";
import { useForm, Controller } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { useSubstituteShoppingItem } from "@/lib/hooks/api/use-shopping";
import { useIngredientCategories } from "@/lib/hooks/api/use-ingredient-categories";
import {
  shoppingItemSubstituteSchema,
  type ShoppingItemSubstituteFormData,
} from "@/lib/schemas/shopping.schema";
import { isValidationError } from "@/lib/api/errors";
import type { NestedShoppingItem, ShoppingItemSubstituteAttributes } from "@/types/models/shopping";

const AUTO_CATEGORY = "__auto__";

interface SubstituteItemDialogProps {
  listId: string;
  item: NestedShoppingItem | null;
  onOpenChange: (open: boolean) => void;
}

const defaults: ShoppingItemSubstituteFormData = { name: "", category_id: AUTO_CATEGORY };

export function SubstituteItemDialog({ listId, item, onOpenChange }: SubstituteItemDialogProps) {
  const substitute = useSubstituteShoppingItem(listId);
  const { data: categoriesData } = useIngredientCategories();
  const categories = categoriesData?.data ?? [];

  const form = useForm<ShoppingItemSubstituteFormData>({
    resolver: zodResolver(shoppingItemSubstituteSchema),
    defaultValues: defaults,
  });

  const itemId = item?.id;
  useEffect(() => {
    if (itemId) {
      form.reset(defaults);
    }
  }, [itemId, form]);

  const onSubmit = async (values: ShoppingItemSubstituteFormData) => {
    if (!item) return;
    const attrs: ShoppingItemSubstituteAttributes = { name: values.name };
    if (values.category_id && values.category_id !== AUTO_CATEGORY) {
      attrs.category_id = values.category_id;
    }
    try {
      await substitute.mutateAsync({ itemId: item.id, attrs });
      onOpenChange(false);
    } catch (err) {
      if (isValidationError(err)) {
        form.setError("name", { message: err.message });
      }
    }
  };

  // A substituted item's original quantity may legitimately be null, so only
  // fall back to the current quantity when the item is not substituted.
  const originalName = item ? (item.original_name ?? item.name) : "";
  const originalQuantity = item ? (item.is_substituted ? item.original_quantity : item.quantity) : null;

  return (
    <Dialog open={item !== null} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Substitute item</DialogTitle>
        </DialogHeader>
        <form onSubmit={form.handleSubmit(onSubmit)} className="space-y-4">
          <p className="text-sm text-muted-foreground">
            Replacing: {originalName}
            {originalQuantity !== null && ` · ${originalQuantity}`}
          </p>

          <div className="space-y-2">
            <Label htmlFor="substitute-name">Substitute</Label>
            <Input id="substitute-name" {...form.register("name")} />
            {form.formState.errors.name && (
              <p className="text-xs text-destructive">{form.formState.errors.name.message}</p>
            )}
          </div>

          <div className="space-y-2">
            <Label htmlFor="substitute-category">Category</Label>
            <Controller
              control={form.control}
              name="category_id"
              render={({ field }) => (
                <Select value={field.value ?? AUTO_CATEGORY} onValueChange={field.onChange}>
                  <SelectTrigger id="substitute-category">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value={AUTO_CATEGORY}>Auto (detect from name)</SelectItem>
                    {categories.map((c) => (
                      <SelectItem key={c.id} value={c.id}>
                        {c.attributes.name}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              )}
            />
          </div>

          <div className="flex justify-end gap-2 pt-2">
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              Cancel
            </Button>
            <Button type="submit" disabled={substitute.isPending}>
              Substitute
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
}
