package tui

// Problems with the [keys] bindings.
const (
	fmtKeyFixed = "keys.%[2]s: %[1]q always quits or closes, so it cannot be bound"
	fmtKeyTwice = "%[1]q is bound to both %[2]s and %[3]s; %[4]s keeps it"
	fmtKeyName  = "keys.%[2]s: no key press is named %[1]q; see the key reference for names"
	fmtKeyNone  = "%s has no key left"
)
