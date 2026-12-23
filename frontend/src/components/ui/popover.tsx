import * as PopoverPrimitive from "@radix-ui/react-popover";

import * as React from "react";

import { SheetHandle, menuSheetClass } from "@/components/ui/sheet-handle";

import { cn } from "@/lib/cn";

import { usePhone } from "@/hooks/use-media-query";

function Popover({ ...props }: React.ComponentProps<typeof PopoverPrimitive.Root>) {
  return <PopoverPrimitive.Root data-slot="popover" {...props} />;
}

function PopoverTrigger({ ...props }: React.ComponentProps<typeof PopoverPrimitive.Trigger>) {
  return <PopoverPrimitive.Trigger data-slot="popover-trigger" {...props} />;
}

// PopoverContent is next to its button. With sheet, it opens from the bottom on a phone.
function PopoverContent({
  className,
  align = "center",
  sideOffset = 4,
  sheet = false,
  children,
  ...props
}: React.ComponentProps<typeof PopoverPrimitive.Content> & { sheet?: boolean }) {
  const phone = usePhone();
  const closeRef = React.useRef<HTMLButtonElement>(null);
  if (sheet && phone) {
    return (
      <PopoverPrimitive.Portal>
        <PopoverPrimitive.Content
          data-slot="popover-content"
          data-sheet
          className={cn(className, menuSheetClass, "px-4 pt-0 pb-[max(1rem,env(safe-area-inset-bottom))]")}
          {...props}
        >
          <SheetHandle onClose={() => closeRef.current?.click()} />
          <PopoverPrimitive.Close ref={closeRef} className="hidden" />
          {children}
        </PopoverPrimitive.Content>
      </PopoverPrimitive.Portal>
    );
  }
  return (
    <PopoverPrimitive.Portal>
      <PopoverPrimitive.Content
        data-slot="popover-content"
        align={align}
        sideOffset={sideOffset}
        className={cn(
          "bg-popover text-popover-foreground data-[state=open]:animate-in data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:fade-in-0 data-[state=closed]:zoom-out-95 data-[state=open]:zoom-in-95 data-[side=bottom]:slide-in-from-top-2 data-[side=left]:slide-in-from-right-2 data-[side=right]:slide-in-from-left-2 data-[side=top]:slide-in-from-bottom-2 z-50 w-72 origin-(--radix-popover-content-transform-origin) rounded-md border p-4 shadow-md outline-hidden",
          className
        )}
        {...props}
      >
        {children}
      </PopoverPrimitive.Content>
    </PopoverPrimitive.Portal>
  );
}

function PopoverAnchor({ ...props }: React.ComponentProps<typeof PopoverPrimitive.Anchor>) {
  return <PopoverPrimitive.Anchor data-slot="popover-anchor" {...props} />;
}

export { Popover, PopoverTrigger, PopoverContent, PopoverAnchor };
