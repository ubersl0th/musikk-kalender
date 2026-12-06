package badge

import "github.com/a-h/templ"

// BadgeArgs defines the properties for the Badge component.
type BadgeArgs struct {
	// Variant: "default", "secondary", "destructive", "outline"
	Variant    string
	Class      string
	Attributes templ.Attributes
}
