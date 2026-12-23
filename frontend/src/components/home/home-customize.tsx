import { ArrowDown, ArrowUp, GripVertical, SlidersHorizontal } from "lucide-react";
import { Reorder, useDragControls } from "motion/react";

import { useId, useState } from "react";

import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { Switch } from "@/components/ui/switch";

import { cn } from "@/lib/cn";
import {
  DEFAULT_SECTION_ORDER,
  type HomeSection,
  orderedSections,
  useHomeSectionsStore,
} from "@/lib/stores/page-store-home-sections";

import { usePhone } from "@/hooks/use-media-query";

const SECTION_LABELS: Record<HomeSection, string> = {
  stats: "Numbers",
  new_sets: "New Sets",
  new_creators: "Creators New to You",
  recommended_sets: "Recommended Sets",
  recently_added: "Recently Added with No Saved Set",
  activity: "Recent Activity",
};

// Shows, hides and moves the Dashboard's sections
export function HomeCustomize() {
  const hiddenSections = useHomeSectionsStore((state) => state.hiddenSections);
  const setSectionHidden = useHomeSectionsStore((state) => state.setSectionHidden);
  const sectionOrder = useHomeSectionsStore((state) => state.sectionOrder);
  const setSectionOrder = useHomeSectionsStore((state) => state.setSectionOrder);
  const resetSections = useHomeSectionsStore((state) => state.resetSections);
  // The order while dragging, saved when it's dropped
  const [dragged, setDragged] = useState<HomeSection[] | null>(null);
  const phone = usePhone();
  const saved = orderedSections(sectionOrder);
  const order = dragged ?? saved;
  const isDefault = hiddenSections.length === 0 && saved.join() === DEFAULT_SECTION_ORDER.join();

  const move = (index: number, by: number) => {
    const next = [...order];
    const [section] = next.splice(index, 1);
    next.splice(index + by, 0, section);
    setSectionOrder(next);
  };

  const drop = () => {
    if (dragged) setSectionOrder(dragged);
    setDragged(null);
  };

  return (
    <Popover modal={phone}>
      <PopoverTrigger asChild>
        <Button variant="outline" size="sm" className="h-8 cursor-pointer">
          <SlidersHorizontal className="h-3.5 w-3.5" />
          Customize
        </Button>
      </PopoverTrigger>
      <PopoverContent sheet align="end" className="w-[min(24rem,calc(100vw-2rem))] p-3">
        <div className="mb-2 flex items-center justify-between gap-2">
          <div>
            <p className="text-sm font-semibold">Dashboard sections</p>
            <p className="text-xs text-muted-foreground">Drag to move, or switch off to hide.</p>
          </div>
          <Button
            variant="ghost"
            size="sm"
            className="h-7 cursor-pointer px-2 text-xs"
            disabled={isDefault}
            onClick={resetSections}
          >
            Reset
          </Button>
        </div>
        <Reorder.Group
          as="ol"
          axis="y"
          values={order}
          onReorder={setDragged}
          className="divide-y divide-border/50 rounded-lg ring-1 ring-inset ring-border/60"
        >
          {order.map((section, index) => (
            <SectionRow
              key={section}
              section={section}
              shown={!hiddenSections.includes(section)}
              first={index === 0}
              last={index === order.length - 1}
              onMove={(by) => move(index, by)}
              onDrop={drop}
              onShownChange={(shown) => setSectionHidden(section, !shown)}
            />
          ))}
        </Reorder.Group>
      </PopoverContent>
    </Popover>
  );
}

// One section, dragged by its handle
function SectionRow({
  section,
  shown,
  first,
  last,
  onMove,
  onDrop,
  onShownChange,
}: {
  section: HomeSection;
  shown: boolean;
  first: boolean;
  last: boolean;
  onMove: (by: number) => void;
  onDrop: () => void;
  onShownChange: (shown: boolean) => void;
}) {
  const id = useId();
  const dragControls = useDragControls();
  const label = SECTION_LABELS[section];
  return (
    <Reorder.Item
      value={section}
      dragListener={false}
      dragControls={dragControls}
      onDragEnd={onDrop}
      whileDrag={{ scale: 1.02, zIndex: 10 }}
      className="relative flex items-center gap-2 bg-popover px-2 py-1.5 first:rounded-t-lg last:rounded-b-lg"
    >
      <button
        type="button"
        className="flex h-8 w-5 shrink-0 cursor-grab touch-none items-center justify-center text-muted-foreground hover:text-foreground active:cursor-grabbing"
        onPointerDown={(e) => dragControls.start(e)}
        aria-label={`Drag ${label} to move it`}
      >
        <GripVertical className="h-4 w-4" />
      </button>
      <Label htmlFor={id} className={cn("min-w-0 flex-1 cursor-pointer text-sm", !shown && "text-muted-foreground")}>
        {label}
      </Label>
      <div className="flex shrink-0 items-center">
        <Button
          variant="ghost"
          size="icon"
          className="h-7 w-7 cursor-pointer"
          disabled={first}
          onClick={() => onMove(-1)}
          aria-label={`Move ${label} up`}
        >
          <ArrowUp className="h-4 w-4" />
        </Button>
        <Button
          variant="ghost"
          size="icon"
          className="h-7 w-7 cursor-pointer"
          disabled={last}
          onClick={() => onMove(1)}
          aria-label={`Move ${label} down`}
        >
          <ArrowDown className="h-4 w-4" />
        </Button>
      </div>
      <Switch id={id} checked={shown} onCheckedChange={onShownChange} className="shrink-0 cursor-pointer" />
    </Reorder.Item>
  );
}
