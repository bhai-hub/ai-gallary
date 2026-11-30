import * as React from "react";
import { cn } from "@/lib/utils";

interface BadgeProps extends React.HTMLAttributes<HTMLSpanElement> {
  variant?: "default" | "accent" | "outline" | "danger";
}

export function Badge({ className, variant = "default", ...props }: BadgeProps) {
  return (
    <span
      className={cn(
        "inline-flex items-center gap-1 rounded-full px-2.5 py-0.5 text-xs font-medium",
        variant === "default" && "bg-[var(--surface-muted)] text-[var(--text-muted)]",
        variant === "accent" && "bg-[var(--accent-soft)] text-[var(--accent)]",
        variant === "outline" && "border border-[var(--border)] text-[var(--text-muted)]",
        variant === "danger" && "bg-red-500/10 text-red-500",
        className
      )}
      {...props}
    />
  );
}
