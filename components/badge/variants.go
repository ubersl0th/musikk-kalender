package badge

import "github.com/ubersl0th/musikk-kalender/components/utils"

// badgeVariants mirrors shadcn/ui New York v4 badge classes.
func badgeVariants(variant, className string) string {
	base := "inline-flex items-center justify-center rounded-md border px-2 py-0.5 text-xs font-medium w-fit whitespace-nowrap shrink-0 [&>svg]:size-3 gap-1 [&>svg]:pointer-events-none transition-[color,box-shadow] overflow-hidden"
	variants := map[string]string{
		"default":     "border-transparent bg-primary text-primary-foreground",
		"secondary":   "border-transparent bg-secondary text-secondary-foreground",
		"destructive": "border-transparent bg-destructive text-white",
		"outline":     "text-foreground",
	}
	if variant == "" {
		variant = "default"
	}
	return utils.TwMerge(base, variants[variant], className)
}
