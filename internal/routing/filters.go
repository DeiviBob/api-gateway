package routing

import "encoding/json"

// Filter is one routes.filters entry with its string args decoded (fuente §4.7). Args that are not
// strings are dropped, so the pipeline sees them as missing.
type Filter struct {
	Name string
	Args map[string]string
}

// RequestFilters returns the route's filters, decoded once when the table was built.
func (r *Route) RequestFilters() []Filter { return r.filters }

// decodeFilters reads the JSON of routes.filters; catalog validated it, so a broken one only means
// "no filters" instead of a failed reload.
func decodeFilters(raw json.RawMessage) []Filter {
	var in []struct {
		Name string          `json:"name"`
		Args json.RawMessage `json:"args"`
	}
	if json.Unmarshal(raw, &in) != nil {
		return nil
	}
	out := make([]Filter, len(in))
	for i, f := range in {
		var args map[string]any
		_ = json.Unmarshal(f.Args, &args) // not an object: no args
		out[i] = Filter{Name: f.Name, Args: map[string]string{}}
		for k, v := range args {
			if s, ok := v.(string); ok {
				out[i].Args[k] = s
			}
		}
	}
	return out
}
