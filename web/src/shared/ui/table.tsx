import * as React from "react"
import { cn } from "@/shared/cn"

function Table({ className, ...props }: React.ComponentProps<"table">) {
  return (
    <div data-slot="table-container" className="relative w-full overflow-x-auto">
      <table
        data-slot="table"
        className={cn("w-full border-separate border-spacing-0 text-[13px]", className)}
        {...props}
      />
    </div>
  )
}

function TableHeader({ className, ...props }: React.ComponentProps<"thead">) {
  return <thead data-slot="table-header" className={className} {...props} />
}

function TableBody({ className, ...props }: React.ComponentProps<"tbody">) {
  return (
    <tbody
      data-slot="table-body"
      className={cn("[&_tr:last-child>*]:border-b-0", className)}
      {...props}
    />
  )
}

function TableFooter({ className, ...props }: React.ComponentProps<"tfoot">) {
  return (
    <tfoot data-slot="table-footer" className={cn("font-medium", className)} {...props} />
  )
}

// Clicks on these keep their own behavior, so a row click never doubles them.
const INTERACTIVE = "a,button,input,select,textarea,label,[role=combobox],[role=switch],[role=checkbox]"

/**
 * `onActivate` makes the whole row clickable, for rows that open a detail.
 * Keep a real link or button inside the row, it is the keyboard path.
 */
function TableRow({
  className,
  onActivate,
  selected,
  onClick,
  ...props
}: React.ComponentProps<"tr"> & { onActivate?: () => void; selected?: boolean }) {
  return (
    <tr
      data-slot="table-row"
      data-state={selected ? "selected" : undefined}
      onClick={(event) => {
        onClick?.(event)
        if (!onActivate || event.defaultPrevented) return
        if ((event.target as HTMLElement).closest(INTERACTIVE)) return
        // A text selection is not a click on the row.
        if (window.getSelection()?.toString()) return
        onActivate()
      }}
      className={cn(
        "transition-colors data-[state=selected]:bg-primary-tint",
        onActivate && "cursor-pointer hover:bg-primary-tint/70",
        className
      )}
      {...props}
    />
  )
}

function TableHead({ className, scope = "col", ...props }: React.ComponentProps<"th">) {
  return (
    <th
      data-slot="table-head"
      scope={scope}
      className={cn(
        "border-b text-left align-middle",
        scope === "row"
          ? "border-line-soft p-3 font-semibold text-ink"
          : "border-line bg-head px-3 py-2.5 font-medium text-muted",
        className
      )}
      {...props}
    />
  )
}

function TableCell({ className, ...props }: React.ComponentProps<"td">) {
  return (
    <td
      data-slot="table-cell"
      className={cn("border-b border-line-soft p-3 align-middle text-ink", className)}
      {...props}
    />
  )
}

function TableCaption({
  className,
  ...props
}: React.ComponentProps<"caption">) {
  return (
    <caption
      data-slot="table-caption"
      className={cn("mt-4 text-sm text-muted-foreground", className)}
      {...props}
    />
  )
}

export {
  Table,
  TableHeader,
  TableBody,
  TableFooter,
  TableHead,
  TableRow,
  TableCell,
  TableCaption,
}
