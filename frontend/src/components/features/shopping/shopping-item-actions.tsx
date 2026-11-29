import { ArrowLeftRight, MoreHorizontal, Trash2, Undo2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import type { NestedShoppingItem } from "@/types/models/shopping";

interface ShoppingItemActionsProps {
  item: NestedShoppingItem;
  onSubstitute: (item: NestedShoppingItem) => void;
  onRemoveSubstitution: (itemId: string) => void;
  onDelete: (itemId: string) => void;
}

export function ShoppingItemActions({
  item,
  onSubstitute,
  onRemoveSubstitution,
  onDelete,
}: ShoppingItemActionsProps) {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        render={
          <Button
            variant="ghost"
            size="icon"
            className="size-11 flex-shrink-0"
            aria-label={`Actions for ${item.name}`}
          />
        }
      >
        <MoreHorizontal className="h-4 w-4" />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        <DropdownMenuItem onClick={() => onSubstitute(item)}>
          <ArrowLeftRight /> Substitute…
        </DropdownMenuItem>
        {item.is_substituted && (
          <DropdownMenuItem onClick={() => onRemoveSubstitution(item.id)}>
            <Undo2 /> Remove substitution
          </DropdownMenuItem>
        )}
        <DropdownMenuSeparator />
        <DropdownMenuItem variant="destructive" onClick={() => onDelete(item.id)}>
          <Trash2 /> Delete
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
