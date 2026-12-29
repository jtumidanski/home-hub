package tools

import (
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// ID inputs are string fields checked with parseID. A uuid.UUID field would
// make the SDK publish a 16-integer array schema and reject normal IDs.
//
// Optional inputs are pointers or omitempty slices: omitted and null both mean
// not supplied.

const defaultPageSize = 50

// inputError is a refused argument; its text reaches the agent.
type inputError string

func (e inputError) Error() string { return string(e) }

// parseID returns value as a canonical UUID.
func parseID(field, value string) (string, error) {
	id, err := uuid.Parse(value)
	if err != nil {
		return "", inputError(field + " must be a valid ID")
	}
	return id.String(), nil
}

// pageArgs returns the paging query of a list whose largest page is max. The
// services replace an oversized page with their default without saying so.
func pageArgs(page, pageSize *int, max int) (url.Values, error) {
	q := url.Values{}
	if page != nil {
		if *page < 1 {
			return nil, inputError("page must be at least 1")
		}
		q.Set("page[number]", strconv.Itoa(*page))
	}
	size := defaultPageSize
	if pageSize != nil {
		size = *pageSize
	}
	if size < 1 || size > max {
		return nil, inputError("page_size must be between 1 and " + strconv.Itoa(max))
	}
	q.Set("page[size]", strconv.Itoa(size))
	return q, nil
}

// setText sets name when an optional string was supplied and is not empty.
func setText(q url.Values, name string, value *string) {
	if value != nil && *value != "" {
		q.Set(name, *value)
	}
}

// setEnum sets name when value was supplied. The services ignore a value they
// do not know, so it is checked here.
func setEnum(q url.Values, name, field string, value *string, allowed ...string) error {
	if value == nil {
		return nil
	}
	if !slices.Contains(allowed, *value) {
		return inputError(field + " must be one of: " + strings.Join(allowed, ", "))
	}
	q.Set(name, *value)
	return nil
}

// setDate sets name when value was supplied.
func setDate(q url.Values, name, field string, value *string) error {
	if value == nil {
		return nil
	}
	if _, err := time.Parse("2006-01-02", *value); err != nil {
		return inputError(field + " must be a date in YYYY-MM-DD format")
	}
	q.Set(name, *value)
	return nil
}

func requireText(field, value string) error {
	if strings.TrimSpace(value) == "" {
		return inputError(field + " must not be empty")
	}
	return nil
}

// errNoFields refuses an update that would change nothing.
const errNoFields = inputError("no fields to update")

// optionalText is a text input of an update tool.
type optionalText struct {
	field string
	value *string
}

// refuseBlank refuses a supplied blank value. The services would ignore it
// without saying so.
func refuseBlank(fields ...optionalText) error {
	for _, f := range fields {
		if f.value != nil && strings.TrimSpace(*f.value) == "" {
			return inputError(f.field + " cannot be cleared; omit it to leave it unchanged")
		}
	}
	return nil
}

// setAttr sets the attribute name when value was supplied.
func setAttr[T any](attributes map[string]any, name string, value *T) {
	if value != nil {
		attributes[name] = *value
	}
}
