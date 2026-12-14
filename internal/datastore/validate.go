package datastore

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// keyPropertyName is the property name that the client library reserves for
// the key of an entity: it leaves a property of that name out of every write.
const keyPropertyName = "__key__"

// Validate reports the first way in which e breaks a rule of the Datastore
// data model, as a *FieldError whose path is relative to e. It complements
// JSONDecoder.Decode, which only checks that a record is shaped like an entity.
//
// The rules do not depend on what e is used for. In particular the key may be
// incomplete, which is right for an entity to insert and wrong for one to
// update: that is for the caller to decide with Key.Incomplete.
func (e *Entity) Validate() error {
	var entity *location
	if e.Key == nil {
		return entity.member("key").errorf("is required")
	}
	if err := validateKey(entity.member("key"), e.Key); err != nil {
		return err
	}
	return validateProperties(entity.member("properties"), e.Properties)
}

// Incomplete reports whether k has neither an ID nor a name, so that Datastore
// would have to allocate an ID for it.
func (k *Key) Incomplete() bool {
	return k.ID == 0 && k.Name == ""
}

// location is where a part of an entity is, as the chain of steps that lead to
// it from the entity, last step first. A nil *location is the entity itself.
//
// Validation descends through every part of every entity but needs a path only
// for the first error. Taking a step is a small allocation of constant size,
// whereas extending a path string would copy it, at a cost that grows with the
// depth for each step.
type location struct {
	parent *location
	name   string // member name, or "" for an array element
	index  int    // of the array element
}

func (l *location) member(name string) *location {
	return &location{parent: l, name: name}
}

func (l *location) element(index int) *location {
	return &location{parent: l, index: index}
}

// String returns the path in the notation of FieldError.Path.
func (l *location) String() string {
	var steps []string
	for ; l != nil; l = l.parent {
		if l.name == "" {
			steps = append(steps, "["+strconv.Itoa(l.index)+"]")
		} else {
			steps = append(steps, "."+l.name)
		}
	}
	slices.Reverse(steps)
	return strings.TrimPrefix(strings.Join(steps, ""), ".")
}

func (l *location) errorf(format string, args ...any) error {
	return &FieldError{Path: l.String(), Err: fmt.Errorf(format, args...)}
}

// validateKey checks the key path that ends in key, which was found at at.
// Only key itself may be incomplete.
func validateKey(at *location, key *Key) error {
	for ; key != nil; key, at = key.Parent, at.member("parent") {
		if key.Kind == "" {
			return at.member("kind").errorf("must not be empty")
		}
		if key.ID != 0 && key.Name != "" {
			return at.errorf("id and name are mutually exclusive")
		}
		if parent := key.Parent; parent != nil {
			if parent.Incomplete() {
				return at.member("parent").errorf("an ancestor key must have an id or a name")
			}
			if parent.Namespace != key.Namespace {
				return at.member("parent").member("namespace").errorf("must be %q like the namespace of the child key, got %q", key.Namespace, parent.Namespace)
			}
		}
	}
	return nil
}

// validateProperties checks the properties of one entity, top-level or
// embedded, which were found at at.
func validateProperties(at *location, properties []Property) error {
	indexes := make(map[string]int, len(properties))
	for i := range properties {
		property := &properties[i]
		propertyAt := at.element(i)

		switch property.Name {
		case "":
			return propertyAt.member("name").errorf("must not be empty")
		case keyPropertyName:
			return propertyAt.member("name").errorf("%q is reserved for the entity key and would not be stored", keyPropertyName)
		}
		if first, ok := indexes[property.Name]; ok {
			return propertyAt.member("name").errorf("duplicate property name %q, already used by %s", property.Name, at.element(first))
		}
		indexes[property.Name] = i

		if err := validateValue(propertyAt.member("value"), &property.Value); err != nil {
			return err
		}
	}
	return nil
}

// validateValue checks the value of a property or array element, whose "value"
// member is at at.
func validateValue(at *location, v *Value) error {
	switch value := v.Value.(type) {
	case []Value:
		for i := range value {
			elementAt := at.element(i)
			if value[i].Type == ArrayType {
				return elementAt.errorf("an array must not directly contain another array")
			}
			if err := validateValue(elementAt.member("value"), &value[i]); err != nil {
				return err
			}
		}

	case GeoPoint:
		// Written so that NaN fails as well.
		if !(value.Lat >= -90 && value.Lat <= 90) {
			return at.member("lat").errorf("must be between -90 and 90, got %v", value.Lat)
		}
		if !(value.Lng >= -180 && value.Lng <= 180) {
			return at.member("lng").errorf("must be between -180 and 180, got %v", value.Lng)
		}

	case *Key:
		if value == nil {
			return at.errorf("must not be null")
		}
		if err := validateKey(at, value); err != nil {
			return err
		}
		if value.Incomplete() {
			return at.errorf("a key value must have an id or a name")
		}

	case []Property:
		return validateProperties(at, value)

	case EmbeddedEntity:
		// The key of an embedded entity is optional and may be incomplete.
		if value.Key != nil {
			if err := validateKey(at.member("key"), value.Key); err != nil {
				return err
			}
		}
		return validateProperties(at.member("properties"), value.Properties)
	}
	return nil
}
