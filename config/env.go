package config

import (
	"os"
	"reflect"
	"strings"

	"github.com/mitchellh/mapstructure"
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

// envKeys lists the keys of the settings of t (a struct) an environment
// variable can set, as dotted paths: its fields with a value of their own
// (a string, a number, a boolean, a list of them), those of the structs it
// holds too. Lists of objects and maps (allowed_sizes, sentry.tags) are
// left to the configuration file.
func envKeys(t reflect.Type, prefix string) []string {
	var keys []string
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
		case reflect.Map, reflect.Func, reflect.Chan, reflect.Interface:
		case reflect.Slice, reflect.Array:
			elem := ft.Elem()
			if elem.Kind() == reflect.Ptr {
				elem = elem.Elem()
			}
			if elem.Kind() != reflect.Struct && elem.Kind() != reflect.Map {
				keys = append(keys, key)
			}
		default:
			keys = append(keys, key)
		}
	}
	return keys
}

// fromEnv sets on config the settings given by environment variables (see
// envName), over those of the configuration file. A list is given
// comma-separated (PICFIT_ALLOWED_ORIGINS=https://a.com,https://b.com).
func fromEnv(config *Config) error {
	values := map[string]any{}
	for _, key := range envKeys(reflect.TypeOf(*config), "") {
		value, ok := os.LookupEnv(envName(key))
		if !ok {
			continue
		}
		parts := strings.Split(key, ".")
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
		DecodeHook:       mapstructure.StringToSliceHookFunc(","),
		WeaklyTypedInput: true,
		Result:           config,
	})
	if err != nil {
		return err
	}
	return decoder.Decode(values)
}
