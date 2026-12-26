package config

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"

	"github.com/go-viper/mapstructure/v2"
)

// EnvPrefix starts the name of each environment variable picfit reads its
// settings from.
const EnvPrefix = "PICFIT_"

// envName is the environment variable of the setting at key: EnvPrefix then
// the key in upper case, its dots and dashes as underscores
// (storage.dst.location: PICFIT_STORAGE_DST_LOCATION).
func envName(key string) string {
	return EnvPrefix + strings.ToUpper(strings.NewReplacer(".", "_", "-", "_").Replace(key))
}

// envKey is a setting an environment variable can set: its dotted path, and
// whether its value is given in JSON (a list of objects, a map).
type envKey struct {
	path string
	json bool
}

// envKeys lists the settings of t (a struct) an environment variable can
// set: its fields with a value of their own (a string, a number, a boolean,
// a list of them, given comma-separated), its lists of objects and maps
// (allowed_sizes, sentry.tags, given in JSON), those of the structs it holds
// too.
func envKeys(t reflect.Type, prefix string) []envKey {
	var keys []envKey
	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		if field.PkgPath != "" {
			continue
		}
		name := strings.Split(field.Tag.Get("mapstructure"), ",")[0]
		if name == "-" {
			continue
		}
		if name == "" {
			name = strings.ToLower(field.Name)
		}
		key := prefix + name

		ft := field.Type
		if ft.Kind() == reflect.Ptr {
			ft = ft.Elem()
		}
		switch ft.Kind() {
		case reflect.Struct:
			keys = append(keys, envKeys(ft, key+".")...)
		case reflect.Func, reflect.Chan, reflect.Interface:
		case reflect.Map:
			keys = append(keys, envKey{path: key, json: true})
		case reflect.Slice, reflect.Array:
			elem := ft.Elem()
			if elem.Kind() == reflect.Ptr {
				elem = elem.Elem()
			}
			complex := elem.Kind() == reflect.Struct || elem.Kind() == reflect.Map
			keys = append(keys, envKey{path: key, json: complex})
		default:
			keys = append(keys, envKey{path: key})
		}
	}
	return keys
}

// fromEnv sets on config the settings given by environment variables (see
// envName), over those of the configuration file. A list is given
// comma-separated (PICFIT_ALLOWED_ORIGINS=https://a.com,https://b.com), a
// list of objects or a map in JSON
// (PICFIT_ALLOWED_SIZES=[{"width":100,"height":100}],
// PICFIT_SENTRY_TAGS={"env":"production"}).
func fromEnv(config *Config) error {
	values := map[string]any{}
	for _, key := range envKeys(reflect.TypeOf(*config), "") {
		name := envName(key.path)
		raw, ok := os.LookupEnv(name)
		if !ok {
			continue
		}
		var value any = raw
		if key.json {
			if err := json.Unmarshal([]byte(raw), &value); err != nil {
				return fmt.Errorf("%s is not valid JSON: %w", name, err)
			}
		}
		parts := strings.Split(key.path, ".")
		node := values
		for _, part := range parts[:len(parts)-1] {
			child, ok := node[part].(map[string]any)
			if !ok {
				child = map[string]any{}
				node[part] = child
			}
			node = child
		}
		node[parts[len(parts)-1]] = value
	}
	if len(values) == 0 {
		return nil
	}

	decoder, err := mapstructure.NewDecoder(&mapstructure.DecoderConfig{
		DecodeHook:       mapstructure.StringToWeakSliceHookFunc(","),
		WeaklyTypedInput: true,
		Result:           config,
	})
	if err != nil {
		return err
	}
	return decoder.Decode(values)
}
