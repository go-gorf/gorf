package gorf

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
	"time"
)

// customSettings reads Settings.Custom into a table by type.
func customSettings(values []any) (map[reflect.Type]any, error) {
	byType := make(map[reflect.Type]any, len(values))
	for _, value := range values {
		if value == nil {
			return nil, errors.New("gorf: Settings.Custom holds a nil value")
		}
		t := reflect.TypeOf(value)
		if _, twice := byType[t]; twice {
			return nil, fmt.Errorf("gorf: Settings.Custom holds two values of type %s", t)
		}
		byType[t] = value
	}
	return byType, nil
}

// SettingsOf returns the project's settings of type T: the value of that
// type in Settings.Custom. An app asks for its own settings by their type,
// so there are no names to misspell.
//
//	type ShopSettings struct{ Currency string }
//
//	func (a *App) Setup(p *gorf.Project) error {
//		shop, ok := gorf.SettingsOf[ShopSettings](p)
//		...
//	}
func SettingsOf[T any](p *Project) (T, bool) {
	value, ok := p.custom[reflect.TypeFor[T]()].(T)
	return value, ok
}

// MustSettingsOf is SettingsOf for settings an app cannot do without: it
// panics, naming the type, when the project was built without them. Called
// from an app's Setup, that stops the program as it starts.
func MustSettingsOf[T any](p *Project) T {
	value, ok := SettingsOf[T](p)
	if !ok {
		panic(fmt.Sprintf("gorf: the project has no settings of type %s; add a value of that type to Settings.Custom", reflect.TypeFor[T]()))
	}
	return value
}

var durationType = reflect.TypeFor[time.Duration]()

// LoadEnv fills the fields of the struct dst points to from the
// environment. A field says which variable it is read from in its env
// tag, and may have a default:
//
//	type ShopSettings struct {
//		Currency string        `env:"SHOP_CURRENCY" default:"EUR"`
//		APIKey   string        `env:"SHOP_API_KEY,required"`
//		Timeout  time.Duration `env:"SHOP_TIMEOUT" default:"5s"`
//		Debug    bool          `env:"SHOP_DEBUG"`
//	}
//
// Fields can be strings, booleans, whole and decimal numbers and
// durations; a field without an env tag is left as it is. Everything that
// is wrong is reported in one error: each variable that is required and
// missing, and each that cannot be read as its field's type.
func LoadEnv(dst any) error {
	v := reflect.ValueOf(dst)
	if v.Kind() != reflect.Pointer || v.IsNil() || v.Elem().Kind() != reflect.Struct {
		return fmt.Errorf("gorf: LoadEnv needs a pointer to a struct, not %T", dst)
	}
	v = v.Elem()
	var problems []error
	for i := 0; i < v.NumField(); i++ {
		field := v.Type().Field(i)
		tag, tagged := field.Tag.Lookup("env")
		if !tagged {
			continue
		}
		name, options, _ := strings.Cut(tag, ",")
		if name == "" || !field.IsExported() {
			problems = append(problems, fmt.Errorf("field %s: an env tag needs a variable's name and an exported field", field.Name))
			continue
		}
		raw, set := os.LookupEnv(name)
		if !set || raw == "" {
			fallback, hasDefault := field.Tag.Lookup("default")
			switch {
			case hasDefault:
				raw = fallback
			case hasOption(options, "required"):
				problems = append(problems, fmt.Errorf("%s is required and not set", name))
				continue
			default:
				continue
			}
		}
		if err := setFromText(v.Field(i), raw); err != nil {
			// What was read is left out: it may be a secret.
			problems = append(problems, fmt.Errorf("%s: %w", name, err))
		}
	}
	return errors.Join(problems...)
}

// setFromText reads text as the field's type and stores it there.
func setFromText(field reflect.Value, text string) error {
	switch {
	case field.Type() == durationType:
		d, err := time.ParseDuration(text)
		if err != nil {
			return errors.New("is not a duration such as 30s or 5m")
		}
		field.SetInt(int64(d))
	case field.Kind() == reflect.String:
		field.SetString(text)
	case field.Kind() == reflect.Bool:
		b, err := strconv.ParseBool(text)
		if err != nil {
			return errors.New("is not true or false")
		}
		field.SetBool(b)
	case field.CanInt():
		n, err := strconv.ParseInt(text, 10, field.Type().Bits())
		if err != nil {
			return errors.New("is not a whole number that fits")
		}
		field.SetInt(n)
	case field.CanUint():
		n, err := strconv.ParseUint(text, 10, field.Type().Bits())
		if err != nil {
			return errors.New("is not a whole number, zero or more, that fits")
		}
		field.SetUint(n)
	case field.CanFloat():
		f, err := strconv.ParseFloat(text, field.Type().Bits())
		if err != nil {
			return errors.New("is not a number")
		}
		field.SetFloat(f)
	default:
		return fmt.Errorf("a field of type %s cannot be read from the environment", field.Type())
	}
	return nil
}
