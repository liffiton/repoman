package ui

import (
	"fmt"
	"slices"

	"github.com/pterm/pterm"
)

// SelectOne prompts the user to choose one of items, listed by the names that describe returns.
func SelectOne[T any](prompt string, items []T, describe func(T) (name, id string)) (T, error) {
	options := uniqueOptions(items, describe)
	selected, err := pterm.DefaultInteractiveSelect.
		WithDefaultText(prompt).
		WithOptions(options).
		WithMaxHeight(15).
		Show()
	if err != nil {
		var zero T
		return zero, err
	}
	return items[slices.Index(options, selected)], nil
}

// uniqueOptions returns the name of each item, with its ID appended if the name occurs
// more than once, as the selection prompt only reports the text of the chosen option.
func uniqueOptions[T any](items []T, describe func(T) (name, id string)) []string {
	counts := make(map[string]int)
	for _, item := range items {
		name, _ := describe(item)
		counts[name]++
	}
	options := make([]string, len(items))
	for i, item := range items {
		name, id := describe(item)
		if counts[name] > 1 {
			name = fmt.Sprintf("%s [%s]", name, id)
		}
		options[i] = name
	}
	return options
}
