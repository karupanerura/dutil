package datastore

import (
	"encoding/json/jsontext"
	"fmt"

	"cloud.google.com/go/datastore"
	"cloud.google.com/go/datastore/apiv1/datastorepb"
)

type Property struct {
	Value
	Name    string `json:"name"`
	NoIndex bool   `json:"noIndex,omitempty"`
}

func NewPropertiesByProtoValueMap(m map[string]any) []Property {
	props := make([]Property, 0, len(m))
	for name, value := range m {
		prop := Property{Name: name}

		v, ok := value.(*datastorepb.Value)
		if !ok {
			panic(fmt.Sprintf("unexpected value type: %T", value))
		}
		prop.fromDatastoreProtoValue(v)

		props = append(props, prop)
	}
	return props
}

func (p *Property) fromDatastoreProperty(prop datastore.Property) {
	p.Name = prop.Name
	p.Value.fromDatastoreValue(prop.Value)
	p.NoIndex = prop.NoIndex
}

func (p *Property) toDatastoreProperty() (prop datastore.Property) {
	prop.Name = p.Name
	prop.Value = p.Value.toDatastoreValue()
	prop.NoIndex = p.NoIndex
	return
}

// UnmarshalJSONFrom reads the name and noIndex members together with the
// members of the embedded Value, whose own method would otherwise be promoted
// and drop them.
func (p *Property) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	var fields struct {
		jsonValueFields
		Name    string `json:"name"`
		NoIndex bool   `json:"noIndex"`
	}
	if err := decodeJSONObject(dec, &fields); err != nil {
		return err
	}
	p.Name, p.NoIndex = fields.Name, fields.NoIndex
	return p.Value.decodeJSON(dec.StackPointer(), fields.jsonValueFields)
}
