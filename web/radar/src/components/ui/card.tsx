import type { HTMLAttributes } from "react";
import { cn } from "@radar/lib/utils";

export function Card({ className, ...props }: HTMLAttributes<HTMLDivElement>) { return <div className={cn("rounded-xl border border-[#ddd5c9] bg-[#fcfaf5] text-[#2a2824] shadow-[0_1px_2px_rgba(62,50,36,.06)]", className)} {...props} />; }
export function CardHeader({ className, ...props }: HTMLAttributes<HTMLDivElement>) { return <div className={cn("flex items-start justify-between gap-4 border-b border-[#ddd5c9] px-5 py-4", className)} {...props} />; }
export function CardTitle({ className, ...props }: HTMLAttributes<HTMLHeadingElement>) { return <h2 className={cn("text-sm font-semibold text-[#2a2824]", className)} {...props} />; }
export function CardContent({ className, ...props }: HTMLAttributes<HTMLDivElement>) { return <div className={cn("p-5", className)} {...props} />; }
