package gorf

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"
)

var timeType = reflect.TypeOf(time.Time{})

// fieldInfo is what a ViewSet knows about one field of its model.
type fieldInfo struct {
	name     string // in the Go struct
	json     string // in a request or reply
	index    []int
	typ      reflect.Type
	readOnly bool // tagged gorf:"readonly": never taken from a request
	required bool
	text     bool // tagged gorf:"text": a string that holds long text
	// What a Serializer adds: a write-only field is taken and never
	// shown; an excluded one is neither.
	writeOnly bool
	excluded  bool
}

// fieldsOf lists the fields of a model that appear in its JSON, with the
// fields of embedded structs among them, as encoding/json has it.
func fieldsOf(t reflect.Type) []fieldInfo {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	var out []fieldInfo
	if t.Kind() == reflect.Struct {
		collectFields(t, nil, &out)
	}
	return out
}

func collectFields(t reflect.Type, prefix []int, out *[]fieldInfo) {
	for i := 0; i < t.NumField(); i++ {
		sf := t.Field(i)
		index := append(append([]int{}, prefix...), i)
		name, _, _ := strings.Cut(sf.Tag.Get("json"), ",")
		if sf.Anonymous && name == "" && sf.Type.Kind() == reflect.Struct && sf.Type != timeType {
			collectFields(sf.Type, index, out)
			continue
		}
		if !sf.IsExported() || name == "-" {
			continue
		}
		if name == "" {
			name = sf.Name
		}
		*out = append(*out, fieldInfo{
			name:     sf.Name,
			json:     name,
			index:    index,
			typ:      sf.Type,
			readOnly: hasOption(sf.Tag.Get("gorf"), "readonly"),
			text:     hasOption(sf.Tag.Get("gorf"), "text") && sf.Type.Kind() == reflect.String,
			required: hasOption(sf.Tag.Get("binding"), "required"),
		})
	}
}

// hasOption reports whether a comma separated struct tag holds the option.
func hasOption(tag, option string) bool {
	for _, part := range strings.Split(tag, ",") {
		if strings.TrimSpace(part) == option {
			return true
		}
	}
	return false
}

// keepReadOnly gives dst the read-only fields of src, so that nothing a
// client sent for them is kept.
func keepReadOnly(fields []fieldInfo, dst, src any) {
	d := reflect.ValueOf(dst).Elem()
	s := reflect.ValueOf(src).Elem()
	for _, f := range fields {
		if f.readOnly {
			d.FieldByIndex(f.index).Set(s.FieldByIndex(f.index))
		}
	}
}

// clearWritable empties every field of obj that a client may set.
func clearWritable(fields []fieldInfo, obj any) {
	v := reflect.ValueOf(obj).Elem()
	for _, f := range fields {
		if !f.readOnly {
			v.FieldByIndex(f.index).SetZero()
		}
	}
}

// findField finds a field by its JSON name.
func findField(fields []fieldInfo, jsonName string) (fieldInfo, bool) {
	for _, f := range fields {
		if f.json == jsonName {
			return f, true
		}
	}
	return fieldInfo{}, false
}

// parse reads a query string value as the field's own type, so that a
// filter compares like with like.
func (f fieldInfo) parse(raw string) (any, error) {
	t := f.typ
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.Bool:
		v, err := strconv.ParseBool(raw)
		if err != nil {
			return nil, fmt.Errorf("must be true or false")
		}
		return v, nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("must be a whole number")
		}
		return v, nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		v, err := strconv.ParseUint(raw, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("must be a whole number, zero or more")
		}
		return v, nil
	case reflect.Float32, reflect.Float64:
		v, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			return nil, fmt.Errorf("must be a number")
		}
		return v, nil
	}
	if t == timeType {
		v, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			return nil, fmt.Errorf("must be a time such as 2006-01-02T15:04:05Z")
		}
		return v, nil
	}
	return raw, nil
}

// Field describes one field of a model as clients see it.
type Field struct {
	// Name is the field's name in JSON.
	Name string `json:"name"`
	// Type is boolean, integer, number, string, datetime, array or object.
	Type     string `json:"type"`
	ReadOnly bool   `json:"read_only"`
	Required bool   `json:"required"`
	Nullable bool   `json:"nullable"`
	// Text is set for a string tagged gorf:"text": one that holds long
	// text, which a form gives room to.
	Text bool `json:"text"`
}

// Describe lists the fields of a model, for code that builds something
// from them, as the admin does its forms.
func Describe[T any]() []Field {
	var out []Field
	for _, f := range fieldsOf(reflect.TypeOf((*T)(nil)).Elem()) {
		schema := typeSchema(f.typ)
		kind, _ := schema["type"].(string)
		if schema["format"] == "date-time" {
			kind = "datetime"
		}
		out = append(out, Field{
			Name:     f.json,
			Type:     kind,
			ReadOnly: f.readOnly,
			Required: f.required,
			Nullable: f.typ.Kind() == reflect.Pointer,
			Text:     f.text,
		})
	}
	return out
}
