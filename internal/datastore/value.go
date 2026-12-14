package datastore

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"time"

	"cloud.google.com/go/datastore"
	"cloud.google.com/go/datastore/apiv1/datastorepb"
)

type Value struct {
	Type  Type `json:"type"`
	Value any  `json:"value"`
}

type EmbeddedEntity struct {
	Key        *Key       `json:"key,omitempty"`
	Properties []Property `json:"properties"`
}

func (v *Value) fromDatastoreProtoValue(src *datastorepb.Value) {
	// NOTE: not fully types supported because actual types are not used (this is just used by the aggregation query)
	switch value := src.ValueType.(type) {
	case *datastorepb.Value_IntegerValue:
		v.Type = IntType
		v.Value = value.IntegerValue
	case *datastorepb.Value_DoubleValue:
		v.Type = FloatType
		v.Value = value.DoubleValue
	case *datastorepb.Value_NullValue:
		v.Type = NullType
		v.Value = nil
	default:
		panic(fmt.Sprintf("unexpected value type: %T", src.ValueType))
	}
}

func (v *Value) fromDatastoreValue(src any) {
	v.Type = getType(src)
	switch v.Type {
	case ArrayType:
		src := src.([]any)
		dest := make([]Value, len(src))
		for i, v := range src {
			dest[i].fromDatastoreValue(v)
		}
		v.Value = dest

	case EntityType:
		src := src.(*datastore.Entity)
		dest := make([]Property, len(src.Properties))
		for i, v := range src.Properties {
			dest[i].fromDatastoreProperty(v)
		}
		if src.Key == nil {
			v.Value = dest
		} else {
			v.Value = EmbeddedEntity{
				Key:        FromDatastoreKey(src.Key),
				Properties: dest,
			}
		}

	case GeoPointType:
		src := src.(datastore.GeoPoint)
		v.Value = GeoPoint(src)

	case KeyType:
		src := src.(*datastore.Key)
		v.Value = FromDatastoreKey(src)

	default:
		v.Value = src
	}
}

func (v *Value) toDatastoreValue() any {
	switch v.Type {
	case ArrayType:
		src := v.Value.([]Value)
		dest := make([]any, len(src))
		for i, v := range src {
			dest[i] = v.toDatastoreValue()
		}
		return dest

	case EntityType:
		var key *datastore.Key
		var properties []Property
		switch src := v.Value.(type) {
		case []Property:
			properties = src
		case EmbeddedEntity:
			properties = src.Properties
			if src.Key != nil {
				key = src.Key.ToDatastore()
			}
		default:
			panic(fmt.Sprintf("unexpected entity value type: %T", v.Value))
		}
		dest := &datastore.Entity{Key: key, Properties: make([]datastore.Property, len(properties))}
		for i, v := range properties {
			dest.Properties[i] = v.toDatastoreProperty()
		}
		return dest

	case GeoPointType:
		src := v.Value.(GeoPoint)
		return datastore.GeoPoint(src)

	case KeyType:
		src := v.Value.(*Key)
		return src.ToDatastore()

	default:
		return v.Value
	}
}

// jsonValueFields are the JSON members that carry a typed value. They are
// shared by array elements and, next to a name, by properties.
type jsonValueFields struct {
	Type  Type         `json:"type"`
	Value rawJSONValue `json:"value"`
}

// rawJSONValue is the JSON of a "value" member, kept until the "type" member
// says how to read it.
type rawJSONValue struct {
	json jsontext.Value
	// offset is where json starts in the input of the decoder that read it, so
	// that a problem found in json later can be located in that input.
	offset int64
}

func (r *rawJSONValue) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	value, err := dec.ReadValue()
	if err != nil {
		return err
	}
	r.json = value.Clone()
	r.offset = dec.InputOffset() - int64(len(value))
	return nil
}

// UnmarshalJSONFrom decodes the tagged union: the type member decides how the
// value member is read. On success v.Value always holds the Go type that
// belongs to v.Type, so later type assertions cannot fail.
func (v *Value) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	var fields jsonValueFields
	if err := decodeJSONObject(dec, &fields); err != nil {
		return err
	}
	return v.decodeJSON(dec.StackPointer(), fields)
}

// decodeJSONObject reads the next value, which must be a JSON object, into the
// struct that fields points to. encoding/json would accept null and leave the
// struct untouched, which the callers could not tell from an empty object.
func decodeJSONObject(dec *jsontext.Decoder, fields any) error {
	if dec.PeekKind() == 'n' {
		// The kind is only a guess from the next byte. Reading the token
		// tells a null from malformed JSON, which is reported as such.
		if _, err := dec.ReadToken(); err != nil {
			return err
		}
		return jsonFormatError("expected object, got null")
	}
	return json.UnmarshalDecode(dec, fields, jsonDecodeOptions)
}

// decodeJSON interprets fields, which were read from the object at pointer.
func (v *Value) decodeJSON(pointer jsontext.Pointer, fields jsonValueFields) (err error) {
	typeAt, valueAt := pointer.AppendToken("type"), pointer.AppendToken("value")

	var value any
	switch fields.Type {
	case ArrayType:
		value, err = decodeJSONValue[[]Value](valueAt, fields.Value)
	case BlobType:
		value, err = decodeJSONValue[[]byte](valueAt, fields.Value)
	case BoolType:
		value, err = decodeJSONValue[bool](valueAt, fields.Value)
	case TimestampType:
		value, err = decodeJSONValue[time.Time](valueAt, fields.Value)
	case EntityType:
		value, err = decodeJSONEntityValue(valueAt, fields.Value)
	case FloatType:
		value, err = decodeJSONValue[float64](valueAt, fields.Value)
	case GeoPointType:
		value, err = decodeJSONGeoPoint(valueAt, fields.Value)
	case IntType:
		value, err = decodeJSONValue[int64](valueAt, fields.Value)
	case KeyType:
		value, err = decodeJSONValue[*Key](valueAt, fields.Value)
	case NullType:
		// A missing value is as unambiguous as an explicit null.
		if raw := fields.Value.json; len(raw) != 0 && raw.Kind() != 'n' {
			err = jsonErrorAt(valueAt, "must be null for type %q", NullType)
		}
	case StringType:
		value, err = decodeJSONValue[string](valueAt, fields.Value)
	case "":
		err = jsonErrorAt(typeAt, "is required")
	default:
		err = jsonErrorAt(typeAt, "unknown type %q", fields.Type)
	}
	if err != nil {
		return err
	}

	v.Type, v.Value = fields.Type, value
	return nil
}

// decodeJSONValue decodes raw, the JSON found at pointer, as a T. Unlike a
// plain unmarshal it refuses a missing value and null, which would otherwise
// turn into the zero value of T without a trace.
func decodeJSONValue[T any](pointer jsontext.Pointer, raw rawJSONValue) (T, error) {
	var value T
	switch {
	case len(raw.json) == 0:
		return value, jsonErrorAt(pointer, "is required")
	case raw.json.Kind() == 'n':
		return value, jsonErrorAt(pointer, "must not be null")
	}
	if err := json.Unmarshal(raw.json, &value, jsonDecodeOptions); err != nil {
		// The error is located relative to raw.json. Make it relative to what
		// the location of raw is relative to: the input of the decoder that
		// read raw. If that is the JSON of an enclosing value, the
		// decodeJSONValue call for that value does the same again.
		if syntactic, ok := errors.AsType[*jsontext.SyntacticError](err); ok {
			// The decoder that read raw found no fault in its syntax. This is a
			// member name that only this decode considers a duplicate, because
			// it matches names case-insensitively.
			syntactic.ByteOffset += raw.offset
		} else if semantic, ok := errors.AsType[*json.SemanticError](err); ok {
			semantic.JSONPointer = pointer + semantic.JSONPointer
		}
		return value, err
	}
	return value, nil
}

// decodeJSONEntityValue decodes an embedded entity, which is written as a
// property array when it has no key and as an object otherwise.
func decodeJSONEntityValue(pointer jsontext.Pointer, raw rawJSONValue) (any, error) {
	switch raw.json.Kind() {
	case '{':
		return decodeJSONValue[EmbeddedEntity](pointer, raw)
	case '"', '0', 'f', 't':
		return nil, jsonErrorAt(pointer, "expected array or object, got %s", jsonKindName(raw.json.Kind()))
	default:
		return decodeJSONValue[[]Property](pointer, raw)
	}
}

func decodeJSONGeoPoint(pointer jsontext.Pointer, raw rawJSONValue) (GeoPoint, error) {
	// Pointers tell a missing coordinate from the equator and the prime meridian.
	fields, err := decodeJSONValue[struct {
		Lat *float64 `json:"lat"`
		Lng *float64 `json:"lng"`
	}](pointer, raw)
	switch {
	case err != nil:
		return GeoPoint{}, err
	case fields.Lat == nil:
		return GeoPoint{}, jsonErrorAt(pointer.AppendToken("lat"), "is required")
	case fields.Lng == nil:
		return GeoPoint{}, jsonErrorAt(pointer.AppendToken("lng"), "is required")
	}
	return GeoPoint{Lat: *fields.Lat, Lng: *fields.Lng}, nil
}
