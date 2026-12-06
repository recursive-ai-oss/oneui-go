package oneui

import (
	"errors"
	"fmt"
	"slices"
	"sync"

	"recursiveai.org/go/oneui/internal/customname"
)

// Errors returned by [Registry]. Test with errors.Is.
var (
	// ErrInvalidTag is returned by [Registry.Define] and [Registry.Create] for
	// a tag that is not a valid custom element name: it must start with a
	// lower-case ASCII letter, contain a hyphen, have no upper-case letter and
	// not be one of the names HTML reserves (annotation-xml, color-profile,
	// font-face, font-face-src, font-face-uri, font-face-format,
	// font-face-name, missing-glyph) (HTML Standard, "valid custom element
	// name").
	ErrInvalidTag = errors.New("oneui: invalid custom element tag")
	// ErrTagDefined is returned by [Registry.Define] for a tag the registry
	// already holds. The first definition stays.
	ErrTagDefined = errors.New("oneui: tag already defined")
	// ErrNilFactory is returned by [Registry.Define] for a nil factory.
	ErrNilFactory = errors.New("oneui: nil component factory")
	// ErrNotDefined is returned by [Registry.Create] for a tag nobody defined.
	ErrNotDefined = errors.New("oneui: tag not defined")
	// ErrFactoryResult is returned by [Registry.Create] when the tag's factory
	// returns nil. It wraps [ErrInvalidOperation].
	ErrFactoryResult = fmt.Errorf("%w: the component factory returned nil", ErrInvalidOperation)
)

// Registry maps custom element tags to top-level components, for a host that
// defines the elements itself (for example to hand them to a page or a script
// runtime). Tags follow the rules of custom element names.
//
// The zero Registry is empty and ready to use. A Registry is safe for use by
// many goroutines; when several define the same tag at once exactly one
// succeeds. It must not be copied after first use.
type Registry struct {
	mu        sync.RWMutex
	factories map[string]func() Component
}

// NewRegistry returns an empty registry, independent of every other.
func NewRegistry() *Registry { return new(Registry) }

var defaultRegistry Registry

// DefaultRegistry returns the one registry of the process. Every call returns
// the same pointer.
func DefaultRegistry() *Registry { return &defaultRegistry }

// Define registers factory for tag. The factory is not called until
// [Registry.Create]; it must return a new component each time. Define returns
// [ErrInvalidTag] for an invalid name, [ErrNilFactory] for a nil factory and
// [ErrTagDefined] when the tag is already defined; the registry is unchanged
// in each case.
func (r *Registry) Define(tag string, factory func() Component) error {
	if !customname.Valid(tag) {
		return fmt.Errorf("%w: %q", ErrInvalidTag, tag)
	}
	if factory == nil {
		return fmt.Errorf("%w for %q", ErrNilFactory, tag)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.factories[tag]; ok {
		return fmt.Errorf("%w: %q", ErrTagDefined, tag)
	}
	if r.factories == nil {
		r.factories = map[string]func() Component{}
	}
	r.factories[tag] = factory
	return nil
}

// IsDefined reports whether tag has a definition. An invalid tag is not
// defined.
func (r *Registry) IsDefined(tag string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	_, ok := r.factories[tag]
	return ok
}

// Create returns a new, unmounted component for tag by calling its factory
// once. It returns [ErrInvalidTag] for an invalid name, [ErrNotDefined] for a
// tag with no definition and [ErrFactoryResult] when the factory returns nil.
// The factory runs outside the registry's lock, so it may use the registry.
func (r *Registry) Create(tag string) (Component, error) {
	if !customname.Valid(tag) {
		return nil, fmt.Errorf("%w: %q", ErrInvalidTag, tag)
	}
	r.mu.RLock()
	f, ok := r.factories[tag]
	r.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrNotDefined, tag)
	}
	c := f()
	if c == nil {
		return nil, fmt.Errorf("%w for %q", ErrFactoryResult, tag)
	}
	return c, nil
}

// Tags returns the defined tags in ordinal (byte-wise) order, as a new slice.
func (r *Registry) Tags() []string {
	r.mu.RLock()
	tags := make([]string, 0, len(r.factories))
	for t := range r.factories {
		tags = append(tags, t)
	}
	r.mu.RUnlock()
	slices.Sort(tags)
	return tags
}
