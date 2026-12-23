import { useMemo, useRef, type Dispatch } from "react";
import GridLayout, {
  useContainerWidth,
  verticalCompactor,
  type Layout,
  type LayoutItem,
} from "react-grid-layout";
import "react-grid-layout/css/styles.css";
import "react-resizable/css/styles.css";
import { findWidget } from "@/lib/dashboard/widget-registry";
import { parseConfig } from "@/lib/dashboard/parse-config";
import { UnknownWidgetPlaceholder } from "@/components/features/dashboard-widgets/unknown-widget-placeholder";
import { GRID_COLUMNS } from "@/lib/dashboard/widget-types";
import type { WidgetInstance } from "@/lib/dashboard/schema";
import type { DraftAction } from "@/pages/dashboard-designer/state";
import { WidgetChrome } from "@/pages/dashboard-designer/widget-chrome";

// Module-level so the config identities stay stable across renders.
const GRID_CONFIG = { cols: GRID_COLUMNS, rowHeight: 60, margin: [8, 8] } as const;
// threshold 0 starts a drag on the first pointer move; RGL's default is 3px.
const DRAG_CONFIG = { bounded: true, handle: ".widget-drag-handle", threshold: 0 };

interface DesignerGridProps {
  widgets: WidgetInstance[];
  dispatch: Dispatch<DraftAction>;
}

/**
 * Merges an RGL Layout[] feedback array onto the current WidgetInstance[]
 * preserving type/config/etc. that RGL doesn't track.
 */
function mergeLayout(widgets: WidgetInstance[], next: Layout): WidgetInstance[] {
  const byId = new Map(next.map((l) => [l.i, l] as const));
  return widgets.map((w) => {
    const l = byId.get(w.id);
    if (!l) return w;
    return { ...w, x: l.x, y: l.y, w: l.w, h: l.h };
  });
}

/**
 * Checks whether two RGL layouts differ in any cell position/size. Used to
 * avoid dispatching `move-or-resize` for RGL's initial synthetic callback
 * (which would mark the draft dirty on mount).
 */
function layoutsEqual(widgets: WidgetInstance[], next: Layout): boolean {
  if (widgets.length !== next.length) return false;
  const byId = new Map(next.map((l) => [l.i, l] as const));
  for (const w of widgets) {
    const l = byId.get(w.id);
    if (!l) return false;
    if (l.x !== w.x || l.y !== w.y || l.w !== w.w || l.h !== w.h) return false;
  }
  return true;
}

export function DesignerGrid({ widgets, dispatch }: DesignerGridProps) {
  const { width, containerRef } = useContainerWidth();
  const sawFirstCallback = useRef(false);
  // Build data-grid per item from the registry (min/max sizing) + current position.
  const items = useMemo(() => {
    return widgets.map((w) => {
      const def = findWidget(w.type);
      const dataGrid: LayoutItem = {
        i: w.id,
        x: w.x,
        y: w.y,
        w: w.w,
        h: w.h,
        ...(def?.minSize.w !== undefined ? { minW: def.minSize.w } : {}),
        ...(def?.minSize.h !== undefined ? { minH: def.minSize.h } : {}),
        ...(def?.maxSize.w !== undefined ? { maxW: def.maxSize.w } : {}),
        ...(def?.maxSize.h !== undefined ? { maxH: def.maxSize.h } : {}),
      };
      return { widget: w, dataGrid };
    });
  }, [widgets]);

  return (
    <GridLayout
      innerRef={containerRef}
      width={width}
      className="designer-grid"
      gridConfig={GRID_CONFIG}
      dragConfig={DRAG_CONFIG}
      compactor={verticalCompactor}
      onLayoutChange={(next: Layout) => {
        // RGL fires onLayoutChange synchronously on mount; ignore the first
        // callback if the layout hasn't actually changed, otherwise every
        // mount would flip the designer into a "dirty" state.
        if (!sawFirstCallback.current) {
          sawFirstCallback.current = true;
          if (layoutsEqual(widgets, next)) return;
        }
        dispatch({ type: "move-or-resize", widgets: mergeLayout(widgets, next) });
      }}
    >
      {items.map(({ widget, dataGrid }) => {
        const def = findWidget(widget.type);
        return (
          <div key={widget.id} data-grid={dataGrid} data-testid={`grid-item-${widget.id}`}>
            <WidgetChrome widget={widget} dispatch={dispatch}>
              {def ? (
                (() => {
                  const { config } = parseConfig(def, widget.config);
                  const Comp = def.component as React.ComponentType<{ config: unknown }>;
                  return <Comp config={config} />;
                })()
              ) : (
                <UnknownWidgetPlaceholder type={widget.type} />
              )}
            </WidgetChrome>
          </div>
        );
      })}
    </GridLayout>
  );
}
