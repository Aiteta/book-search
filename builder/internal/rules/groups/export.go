package groups

// Exported helpers for the builder.

// IsReport: a measured-only group (never a drop).
func IsReport(name string) bool {
	for _, g := range Groups {
		if g.Name == name {
			return g.Report
		}
	}
	return false
}

// Names lists every rule this package can switch: the groups, "microform" and "junk".
func Names() []string {
	var out []string
	for _, g := range Groups {
		out = append(out, g.Name)
	}
	return append(out, "microform", "junk")
}

// SetEnabled switches rules on (on[name] = true) and every other one off.
func SetEnabled(on map[string]bool) {
	for k := range Off {
		delete(Off, k)
	}
	for _, n := range Names() {
		if !on[n] {
			Off[n] = true
		}
	}
}
