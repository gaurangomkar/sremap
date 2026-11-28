package extract

// Registry is an ordered list of extractors. The first one that matches a
// file handles it.
type Registry struct {
	list []Extractor
}

// NewRegistry builds a registry from the given extractors.
func NewRegistry(ex ...Extractor) *Registry {
	return &Registry{list: ex}
}

// Add appends an extractor.
func (r *Registry) Add(e Extractor) { r.list = append(r.list, e) }

// For returns the extractor for a path, or nil.
func (r *Registry) For(path string, includeTests bool) Extractor {
	for _, e := range r.list {
		if e.Match(path, includeTests) {
			return e
		}
	}
	return nil
}

// All returns the extractors in order.
func (r *Registry) All() []Extractor { return r.list }
