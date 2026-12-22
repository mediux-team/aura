import type { LucideIcon } from "lucide-react";

import React from "react";

import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectLabel,
  SelectSeparator,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";

import { cn } from "@/lib/cn";

export interface BulkActionGroup<T extends string> {
  group: string;
  actions: {
    value: T;
    label: string;
    icon: LucideIcon;
    iconClassName?: string; // The color the icon has on the page, gray without one
    destructive?: boolean; // Shows the action in red
  }[];
}

// The icon of a Bulk Edit action, for its run button
export const bulkActionIcon = <T extends string>(groups: BulkActionGroup<T>[], value: T | "") =>
  groups.flatMap((group) => group.actions).find((action) => action.value === value)?.icon;

// The list of actions in the Bulk Edit bar
export function BulkActionSelect<T extends string>({
  groups,
  value,
  onChange,
}: {
  groups: BulkActionGroup<T>[];
  value: T | "";
  onChange: (value: T) => void;
}) {
  return (
    <Select value={value} onValueChange={(next) => onChange(next as T)}>
      <SelectTrigger className="h-8 w-auto min-w-0 shrink rounded-full border-0 text-xs sm:min-w-[150px] [&>span]:truncate shadow-none focus-visible:ring-1">
        <SelectValue placeholder="Choose an action" />
      </SelectTrigger>
      <SelectContent className="z-102">
        {groups.map((group, index) => (
          <React.Fragment key={group.group}>
            {index > 0 && <SelectSeparator />}
            <SelectGroup>
              <SelectLabel>{group.group}</SelectLabel>
              {group.actions.map((action) => (
                <SelectItem
                  key={action.value}
                  value={action.value}
                  icon={<action.icon className={cn(action.iconClassName, action.destructive && "text-destructive")} />}
                  className={cn(
                    action.destructive && "text-destructive focus:bg-destructive/20 focus:text-destructive"
                  )}
                >
                  {action.label}
                </SelectItem>
              ))}
            </SelectGroup>
          </React.Fragment>
        ))}
      </SelectContent>
    </Select>
  );
}
