// Package domain holds the business entities and the JSON contract of the API.
// It depends on nothing else inside the module.
package domain

import "errors"

// ErrNotFound is returned by repositories when a requested entity does not exist.
var ErrNotFound = errors.New("not found")

// InputError reports a request value the caller has to correct. Message is
// shown to clients, so it must not contain internal details.
type InputError struct {
	Field   string
	Message string
}

func (e *InputError) Error() string { return "invalid " + e.Field + ": " + e.Message }

// FilterAll is the filter value that disables a list filter.
const FilterAll = "ALL"
