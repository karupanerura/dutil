package datastore

import (
	"encoding/json"
	"fmt"
)

type rawObject map[string]json.RawMessage

func readField(raw json.RawMessage, path string, out any) error {
	if len(raw) == 0 || string(raw) == "null" {
		return fmt.Errorf("%s: required", path)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}
func DecodeMutationEntity(raw json.RawMessage, complete bool) (*Entity, error) {
	var obj rawObject
	if err := readField(raw, "root", &obj); err != nil {
		return nil, err
	}
	k, err := mutationKey(obj["key"], "key", complete)
	if err != nil {
		return nil, err
	}
	e := &Entity{Key: k}
	if props, ok := obj["properties"]; ok {
		e.Properties, err = mutationProperties(props, "properties")
		if err != nil {
			return nil, err
		}
	}
	if meta := obj["metadata"]; meta != nil {
		if err = json.Unmarshal(meta, &e.Metadata); err != nil {
			return nil, fmt.Errorf("metadata: %w", err)
		}
	}
	return e, nil
}
func mutationKey(raw json.RawMessage, path string, complete bool) (*Key, error) {
	var obj rawObject
	if err := readField(raw, path, &obj); err != nil {
		return nil, err
	}
	var k Key
	if err := readField(obj["kind"], path+".kind", &k.Kind); err != nil {
		return nil, err
	}
	if k.Kind == "" {
		return nil, fmt.Errorf("%s.kind: empty", path)
	}
	for field, out := range map[string]any{"id": &k.ID, "name": &k.Name, "namespace": &k.Namespace} {
		if v := obj[field]; v != nil {
			if err := readField(v, path+"."+field, out); err != nil {
				return nil, err
			}
		}
	}
	if obj["id"] != nil && obj["name"] != nil {
		return nil, fmt.Errorf("%s: id and name are mutually exclusive", path)
	}
	if complete && k.ID == 0 && k.Name == "" {
		return nil, fmt.Errorf("%s: complete key required", path)
	}
	if parent := obj["parent"]; parent != nil {
		var err error
		k.Parent, err = mutationKey(parent, path+".parent", true)
		if err != nil {
			return nil, err
		}
		if k.Parent.Namespace != k.Namespace {
			return nil, fmt.Errorf("%s.parent.namespace: namespace mismatch", path)
		}
	}
	return &k, nil
}
func mutationProperties(raw json.RawMessage, path string) ([]Property, error) {
	var items []json.RawMessage
	if err := readField(raw, path, &items); err != nil {
		return nil, err
	}
	props := make([]Property, len(items))
	for i, item := range items {
		p := fmt.Sprintf("%s[%d]", path, i)
		var obj rawObject
		if err := readField(item, p, &obj); err != nil {
			return nil, err
		}
		if err := readField(obj["name"], p+".name", &props[i].Name); err != nil {
			return nil, err
		}
		if props[i].Name == "" {
			return nil, fmt.Errorf("%s.name: empty", p)
		}
		if v := obj["noIndex"]; v != nil {
			if err := readField(v, p+".noIndex", &props[i].NoIndex); err != nil {
				return nil, err
			}
		}
		v, err := mutationValue(obj, p)
		if err != nil {
			return nil, err
		}
		props[i].Value = v
	}
	return props, nil
}
func mutationValue(obj rawObject, path string) (v Value, err error) {
	if err = readField(obj["type"], path+".type", &v.Type); err != nil {
		return
	}
	raw := obj["value"]
	p := path + ".value"
	if raw == nil {
		return v, fmt.Errorf("%s: required", p)
	}
	switch v.Type {
	case ArrayType:
		var items []json.RawMessage
		if err = readField(raw, p, &items); err != nil {
			return
		}
		values := make([]Value, len(items))
		for i, item := range items {
			elementPath := fmt.Sprintf("%s[%d]", p, i)
			var element rawObject
			if err = readField(item, elementPath, &element); err != nil {
				return
			}
			values[i], err = mutationValue(element, elementPath)
			if err != nil {
				return
			}
		}
		v.Value = values
	case KeyType:
		v.Value, err = mutationKey(raw, p, true)
	case EntityType:
		if raw[0] == '[' {
			v.Value, err = mutationProperties(raw, p)
			return
		}
		var embedded rawObject
		if err = readField(raw, p, &embedded); err != nil {
			return
		}
		var e EmbeddedEntity
		if k := embedded["key"]; k != nil {
			e.Key, err = mutationKey(k, p+".key", false)
			if err != nil {
				return
			}
		}
		e.Properties, err = mutationProperties(embedded["properties"], p+".properties")
		v.Value = e
	case NullType:
		if string(raw) != "null" {
			err = fmt.Errorf("%s: expected null", p)
		}
	case BoolType, StringType, FloatType, IntType, BlobType, TimestampType, GeoPointType:
		if string(raw) == "null" && v.Type != BlobType {
			return v, fmt.Errorf("%s: unexpected null", p)
		}
		if v.Type == BlobType && raw[0] != '"' && string(raw) != "null" {
			return v, fmt.Errorf("%s: expected base64 string", p)
		}
		if v.Type == GeoPointType {
			var coords rawObject
			if err = readField(raw, p, &coords); err != nil {
				return
			}
			for _, field := range []string{"lat", "lng"} {
				var n float64
				if err = readField(coords[field], p+"."+field, &n); err != nil {
					return
				}
			}
		}
		envelope, _ := json.Marshal(obj)
		if err = v.UnmarshalJSON(envelope); err != nil {
			err = fmt.Errorf("%s: %w", p, err)
		}
	default:
		err = fmt.Errorf("%s.type: unknown type %q", path, v.Type)
	}
	return
}
