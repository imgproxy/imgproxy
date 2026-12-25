package svg

import (
	"fmt"
	"strings"

	"github.com/imgproxy/imgproxy/v4/internal/collections"
)

// validateListOverrides checks the user's allowlist entries without building
// the list. An entry that is only a sign ("+" or "-") is an error.
func validateListOverrides(entries []string) error {
	for _, entry := range entries {
		entry = strings.TrimSpace(entry)

		if len(entry) == 0 || (entry[0] != '+' && entry[0] != '-') {
			continue
		}

		if len(strings.TrimSpace(entry[1:])) == 0 {
			return fmt.Errorf("an empty +/- entry: %q", entry)
		}
	}

	return nil
}

// applyListOverrides builds an allowlist from the defaults and the user's
// entries. Entries are "+name" (add), "-name" (remove) and "name" (replace).
//
// Bare entries are collected first: when there is at least one, they become
// the base list and the defaults are dropped. Otherwise the base is the
// defaults. Then "+" and "-" entries are applied to the base in order.
//
// Names are case-insensitive. Empty entries and entries that are only
// a sign ("+" or "-") are ignored; validateListOverrides reports the latter.
func applyListOverrides(defaults, entries []string) collections.FoldedStringSet {
	var (
		bare []string
		// name -> true to add, false to remove. The last entry for a name wins.
		modifiers = make(map[string]bool)
	)

	for _, entry := range entries {
		entry = strings.ToLower(strings.TrimSpace(entry))
		if len(entry) == 0 {
			continue
		}

		if entry[0] != '+' && entry[0] != '-' {
			bare = append(bare, entry)
			continue
		}

		name := strings.TrimSpace(entry[1:])
		if len(name) == 0 {
			continue
		}

		modifiers[name] = entry[0] == '+'
	}

	base := defaults
	if len(bare) > 0 {
		base = bare
	}

	set := collections.NewFoldedStringSet(base...)

	for name, add := range modifiers {
		if add {
			set.Add(name)
		} else {
			set.Remove(name)
		}
	}

	return set
}
