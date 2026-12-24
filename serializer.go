package gorf

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"sort"

	"github.com/gin-gonic/gin"
)

// Serializer says how a ViewSet shows a model and what it takes for one,
// where the model's own struct tags do not say enough. It does the work
// of a Django REST framework serializer class, and is optional: a ViewSet
// without one shows and takes every field the model's JSON has.
//
//	&gorf.ViewSet[Account]{
//		Repo: repo,
//		Serializer: &gorf.Serializer[Account]{
//			Exclude:   []string{"internal_note"},
//			ReadOnly:  []string{"balance"},
//			WriteOnly: []string{"password"},
//			Computed: map[string]func(*gin.Context, *Account) any{
//				"display_name": func(_ *gin.Context, a *Account) any { return a.First + " " + a.Last },
//			},
//			Validate: func(_ *gin.Context, a *Account) error {
//				if a.Ends.Before(a.Starts) {
//					return gorf.Invalid(map[string]string{"ends": "must be after starts"})
//				}
//				return nil
//			},
//		},
//	}
//
// Fields are named by their JSON names. Naming one the model does not
// have is a mistake that Register panics on.
type Serializer[T any] struct {
	// Fields are the only ones shown and taken, as Meta.fields is. Unless
	// set, all are.
	Fields []string
	// Exclude are neither shown nor taken, as Meta.exclude is.
	Exclude []string
	// ReadOnly are shown and never taken from a request, like those
	// tagged gorf:"readonly".
	ReadOnly []string
	// WriteOnly are taken from a request and never shown, as a password is.
	WriteOnly []string
	// Computed adds fields that are worked out for each object and not
	// stored, as a SerializerMethodField does. They are shown after the
	// model's own fields and never taken.
	Computed map[string]func(c *gin.Context, obj *T) any
	// Validate checks an object as a whole before it is stored, after
	// each field has passed its own rules: the place for a rule about two
	// fields at once. It may also fill fields in, such as the owner from
	// the signed-in user. Return gorf.Invalid to say which fields are wrong.
	Validate func(c *gin.Context, obj *T) error
}

// apply marks the model's fields as the serializer has them.
func (s *Serializer[T]) apply(fields []fieldInfo) ([]fieldInfo, error) {
	for setting, names := range map[string][]string{
		"Fields": s.Fields, "Exclude": s.Exclude, "ReadOnly": s.ReadOnly, "WriteOnly": s.WriteOnly,
	} {
		for _, name := range names {
			if _, ok := findField(fields, name); !ok {
				return nil, fmt.Errorf("the model has no field %q, which the serializer's %s names", name, setting)
			}
		}
	}
	for name := range s.Computed {
		if _, ok := findField(fields, name); ok {
			return nil, fmt.Errorf("the serializer computes %q, which the model already has", name)
		}
	}
	out := slices.Clone(fields)
	for i := range out {
		f := &out[i]
		if slices.Contains(s.Exclude, f.json) || (len(s.Fields) > 0 && !slices.Contains(s.Fields, f.json)) {
			f.excluded, f.readOnly = true, true
			continue
		}
		if slices.Contains(s.WriteOnly, f.json) {
			if f.readOnly || slices.Contains(s.ReadOnly, f.json) {
				return nil, fmt.Errorf("the field %q is both read-only and write-only", f.json)
			}
			f.writeOnly = true
		}
		if slices.Contains(s.ReadOnly, f.json) {
			f.readOnly = true
		}
	}
	return out, nil
}

// computed lists the names of the computed fields, in order.
func (s *Serializer[T]) computed() []string {
	names := make([]string, 0, len(s.Computed))
	for name := range s.Computed {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// shown is an object as a reply has it: the fields that may be seen, in
// the model's order, then the computed ones.
type shown struct {
	names  []string
	values []json.RawMessage
}

// MarshalJSON writes the fields in their order, which a map would lose.
func (s shown) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, name := range s.names {
		if i > 0 {
			b.WriteByte(',')
		}
		key, _ := json.Marshal(name)
		b.Write(key)
		b.WriteByte(':')
		b.Write(s.values[i])
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// show turns an object into what a reply holds of it.
func (rs *resource[T]) show(c *gin.Context, obj *T) (any, error) {
	if rs.serializer == nil {
		return obj, nil
	}
	raw, err := json.Marshal(obj)
	if err != nil {
		return nil, err
	}
	var all map[string]json.RawMessage
	if err := json.Unmarshal(raw, &all); err != nil {
		return nil, err
	}
	var out shown
	for _, f := range rs.fields {
		if value, ok := all[f.json]; ok && !f.excluded && !f.writeOnly {
			out.names = append(out.names, f.json)
			out.values = append(out.values, value)
		}
	}
	for _, name := range rs.computed {
		value, err := json.Marshal(rs.serializer.Computed[name](c, obj))
		if err != nil {
			return nil, fmt.Errorf("the computed field %q: %w", name, err)
		}
		out.names = append(out.names, name)
		out.values = append(out.values, value)
	}
	return out, nil
}

// reply sends an object as the serializer shows it.
func (rs *resource[T]) reply(c *gin.Context, status int, obj *T) {
	out, err := rs.show(c, obj)
	if err != nil {
		Fail(c, err)
		return
	}
	c.JSON(status, out)
}
