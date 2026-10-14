import { cva, type VariantProps } from "class-variance-authority";
import { LoaderCircle } from "lucide-react";
import type { ComponentProps } from "react";
import { cn } from "../../lib/cn";

export const buttonVariants = cva(
  "inline-flex shrink-0 cursor-pointer items-center justify-center gap-2 whitespace-nowrap rounded-md text-[14px] leading-none outline-none transition-[background-color,color,box-shadow,transform] duration-150 ease-out select-none focus-visible:shadow-focus active:scale-[0.97] disabled:cursor-not-allowed disabled:active:scale-100 motion-reduce:active:scale-100 [&_svg]:size-4 [&_svg]:shrink-0",
  {
    variants: {
      variant: {
        primary:
          "bg-fg font-medium text-background hover:bg-fg-hover disabled:bg-recessed disabled:text-fg-muted",
        secondary:
          "bg-surface font-medium text-fg shadow-border hover:bg-hover disabled:text-fg-muted",
        ghost: "text-fg-secondary hover:bg-hover hover:text-fg",
      },
      size: {
        icon: "size-8",
        sm: "h-8 px-3",
        md: "h-10 px-4",
        lg: "h-12 px-5",
      },
    },
    defaultVariants: {
      variant: "secondary",
      size: "md",
    },
  },
);

export type ButtonVariants = VariantProps<typeof buttonVariants>;

export function Button({
  className,
  variant,
  size,
  type = "button",
  pending = false,
  children,
  ...props
}: ComponentProps<"button"> & ButtonVariants & { pending?: boolean }) {
  return (
    <button
      type={type}
      aria-busy={pending || undefined}
      className={cn(buttonVariants({ variant, size }), className)}
      {...props}
    >
      {pending ? <LoaderCircle aria-hidden className="motion-safe:animate-spin" /> : null}
      {children}
    </button>
  );
}
