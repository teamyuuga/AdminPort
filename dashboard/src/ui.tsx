import type { ComponentProps } from "react";
import { cva, type VariantProps } from "class-variance-authority";
import { clsx } from "clsx";
import { twMerge } from "tailwind-merge";
const button = cva(
  "inline-flex items-center justify-center gap-2 rounded-lg px-4 py-2 text-sm font-semibold transition-colors disabled:opacity-50",
  {
    variants: {
      variant: {
        default: "bg-[var(--accent)] text-[var(--base)] hover:opacity-85",
        outline: "border border-[var(--line)] hover:bg-[var(--wash)]",
        danger: "bg-red-700 text-white hover:bg-red-800",
      },
    },
    defaultVariants: { variant: "default" },
  },
);
export function Button({
  variant,
  className,
  ...props
}: ComponentProps<"button"> & VariantProps<typeof button>) {
  return (
    <button
      className={twMerge(clsx(button({ variant }), className))}
      {...props}
    />
  );
}
