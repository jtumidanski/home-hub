import { describe, it, expect } from "vitest";
import { seedLayout } from "@/lib/dashboard/seed-layout";
import { kioskSeedLayout } from "@/lib/dashboard/kiosk-seed-layout";
import { widgetRegistry, findWidget } from "@/lib/dashboard/widget-registry";
import { WIDGET_TYPES } from "@/lib/dashboard/widget-types";

// Opt-in widgets intentionally absent from the seed layouts (see task-060 PRD non-goals).
const UNSEEDED_TYPES = new Set<string>(["nfl-scores"]);

describe("dashboard parity — seed layouts against widget registry", () => {
  it("union of seedLayout + kioskSeedLayout covers every registry type", () => {
    const seeded = new Set([
      ...seedLayout().widgets.map((w) => w.type),
      ...kioskSeedLayout().widgets.map((w) => w.type),
    ]);
    for (const def of widgetRegistry) {
      if (UNSEEDED_TYPES.has(def.type)) continue;
      expect(seeded.has(def.type), `${def.type} appears in registry but not in any seed layout`).toBe(true);
    }
  });

  it("every seeded widget resolves via findWidget", () => {
    for (const w of [...seedLayout().widgets, ...kioskSeedLayout().widgets]) {
      expect(findWidget(w.type), `missing registry entry for ${w.type}`).toBeDefined();
    }
  });

  it("WIDGET_TYPES is fully covered by the union of seed layouts", () => {
    const seeded = new Set([
      ...seedLayout().widgets.map((w) => w.type),
      ...kioskSeedLayout().widgets.map((w) => w.type),
    ]);
    for (const t of WIDGET_TYPES) {
      if (UNSEEDED_TYPES.has(t)) continue;
      expect(seeded.has(t), `allowlist contains ${t} but neither seed layout includes it`).toBe(true);
    }
  });

  it("every unseeded exemption is a registered type and absent from both seeds", () => {
    const seeded = new Set([
      ...seedLayout().widgets.map((w) => w.type),
      ...kioskSeedLayout().widgets.map((w) => w.type),
    ]);
    for (const t of UNSEEDED_TYPES) {
      expect(findWidget(t), `${t} is exempted but not a registered type`).toBeDefined();
      expect(seeded.has(t), `${t} is exempted but appears in a seed layout; remove the exemption`).toBe(false);
    }
  });
});
