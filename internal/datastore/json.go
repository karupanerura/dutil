package datastore

import (
	jsonv1 "encoding/json"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strconv"
	"strings"
	"time"
)

// jsonDecodeOptions is the one definition of how dutil reads its JSON format.
// Every decode in this package passes it, so the meaning of a document never
// depends on which command reads it.
//
// Field names match case-insensitively, with underscores and dashes
// significant, because that is how the format has always been read: a stricter
// match would silently drop a "Properties" member or move a key out of its
// "Namespace". For the same reason base64 may still contain line breaks and
// timestamps may still deviate from RFC 3339 in the ways encoding/json (v1)
// tolerated. Everything else is the encoding/json/v2 default. In particular
// duplicate member names and invalid UTF-8 are errors, and unknown members are
// ignored.
var jsonDecodeOptions = json.JoinOptions(
	json.MatchCaseInsensitiveNames(true),
	jsonv1.MatchCaseSensitiveDelimiter(true),
	jsonv1.ParseBytesWithLooseRFC4648(true),
	jsonv1.ParseTimeWithLooseRFC3339(true),
)

// JSONDecoder reads a stream of JSON values in dutil's format, such as the JSON
// Lines written by the read commands. Values may be separated by any
// whitespace.
type JSONDecoder struct {
	dec    *jsontext.Decoder
	record int
}

func NewJSONDecoder(r io.Reader) *JSONDecoder {
	return &JSONDecoder{dec: jsontext.NewDecoder(r)}
}

// Decode reads the next record into v, which is typically a **Entity or a
// **Key so that a JSON null record leaves a nil pointer.
//
// It returns io.EOF when the input has no more records. Input that is not
// well-formed JSON yields a *JSONSyntaxError, and well-formed input that does
// not fit the format yields a *FieldError. Decode checks the shape of a record
// and that every value matches its declared type; it does not check the rules
// that Entity.Validate enforces. A JSONDecoder must not be used after an error.
func (d *JSONDecoder) Decode(v any) error {
	err := json.UnmarshalDecode(d.dec, v, jsonDecodeOptions)
	switch {
	case err == nil:
		d.record++
		return nil
	case err == io.EOF:
		return io.EOF
	}

	record := d.record + 1
	if syntactic, ok := errors.AsType[*jsontext.SyntacticError](err); ok {
		cause := syntactic.Err
		if errors.Is(cause, jsontext.ErrDuplicateName) {
			cause = fmt.Errorf("duplicate object member name %q", syntactic.JSONPointer.LastToken())
		}
		return &JSONSyntaxError{Record: record, Offset: syntactic.ByteOffset, Err: cause}
	}
	if semantic, ok := errors.AsType[*json.SemanticError](err); ok {
		return &FieldError{Record: record, Path: formatJSONPointer(semantic.JSONPointer), Err: semanticCause(semantic)}
	}
	return fmt.Errorf("record %d: %w", record, err)
}

// RecordError attributes err, a problem found in the record that Decode read
// last, to that record. If err is a *FieldError its path is kept.
func (d *JSONDecoder) RecordError(err error) error {
	if fieldErr, ok := errors.AsType[*FieldError](err); ok {
		located := *fieldErr
		located.Record = d.record
		return &located
	}
	return &FieldError{Record: d.record, Err: err}
}

// JSONSyntaxError reports input that is not well-formed JSON: malformed or
// truncated text, a duplicate object member name, or invalid UTF-8.
type JSONSyntaxError struct {
	Record int   // 1-based number of the record that could not be read
	Offset int64 // 0-based byte offset of the problem from the start of the input
	Err    error
}

func (e *JSONSyntaxError) Error() string {
	return fmt.Sprintf("record %d, offset %d: %v", e.Record, e.Offset, e.Err)
}

func (e *JSONSyntaxError) Unwrap() error { return e.Err }

// FieldError reports a part of a well-formed JSON record that is not valid.
type FieldError struct {
	Record int    // 1-based record number, or 0 if the record is not known
	Path   string // location in the record such as "properties[0].value[1].value", or "" for the record itself
	Err    error
}

func (e *FieldError) Error() string {
	var location string
	switch {
	case e.Record != 0 && e.Path != "":
		location = fmt.Sprintf("record %d, %s", e.Record, e.Path)
	case e.Record != 0:
		location = fmt.Sprintf("record %d", e.Record)
	default:
		location = e.Path
	}
	if location == "" {
		return e.Err.Error()
	}
	return location + ": " + e.Err.Error()
}

func (e *FieldError) Unwrap() error { return e.Err }

// formatJSONPointer renders a JSON Pointer in the notation of FieldError.Path.
func formatJSONPointer(pointer jsontext.Pointer) string {
	var path strings.Builder
	for token := range pointer.Tokens() {
		switch {
		case isArrayIndex(token):
			path.WriteString("[" + token + "]")
		case path.Len() == 0:
			path.WriteString(token)
		default:
			path.WriteString("." + token)
		}
	}
	return path.String()
}

func isArrayIndex(token string) bool {
	if token == "" {
		return false
	}
	for _, c := range token {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// jsonFormatError is a rule of dutil's format that a value breaks, as opposed
// to a mismatch between JSON and Go types that encoding/json reports by itself.
type jsonFormatError string

func (e jsonFormatError) Error() string { return string(e) }

// jsonErrorAt reports a jsonFormatError at pointer, which is relative to the
// value that the innermost running decode call started from.
func jsonErrorAt(pointer jsontext.Pointer, format string, args ...any) error {
	return &json.SemanticError{
		JSONPointer: pointer,
		// Always set: encoding/json (v1) formats the type unconditionally
		// if such an error ever reaches a caller that decodes with it.
		GoType: reflect.TypeFor[Value](),
		Err:    jsonFormatError(fmt.Sprintf(format, args...)),
	}
}

// semanticCause describes what is wrong, without the location that
// SemanticError.Error would repeat.
func semanticCause(e *json.SemanticError) error {
	if cause, ok := errors.AsType[jsonFormatError](e.Err); ok {
		return cause
	}

	want := expectedJSON(e.GoType)
	got := jsonKindName(e.JSONKind)
	switch {
	case got == "":
		if e.Err != nil {
			return fmt.Errorf("expected %s: %w", want, e.Err)
		}
		return fmt.Errorf("expected %s", want)
	case e.JSONKind == '0' && len(e.JSONValue) != 0:
		if errors.Is(e.Err, strconv.ErrRange) {
			return fmt.Errorf("expected %s, got number %s: %w", want, e.JSONValue, strconv.ErrRange)
		}
		// Any other cause only says that the number has the wrong syntax
		// for the type, which the expectation already does.
		return fmt.Errorf("expected %s, got number %s", want, e.JSONValue)
	case e.Err != nil:
		return fmt.Errorf("expected %s, got %s: %w", want, got, e.Err)
	default:
		return fmt.Errorf("expected %s, got %s", want, got)
	}
}

// expectedJSON names the JSON that decodes into a Go value of type t.
func expectedJSON(t reflect.Type) string {
	if t == nil {
		return "a different value"
	}
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t {
	case reflect.TypeFor[time.Time]():
		return "RFC 3339 timestamp string"
	case reflect.TypeFor[[]byte]():
		return "base64 string"
	}
	switch t.Kind() {
	case reflect.Bool:
		return "boolean"
	case reflect.Int64:
		return "integer"
	case reflect.Float64:
		return "number"
	case reflect.String:
		return "string"
	case reflect.Slice:
		return "array"
	case reflect.Struct:
		return "object"
	default:
		return t.String()
	}
}

func jsonKindName(kind jsontext.Kind) string {
	switch kind {
	case 'n':
		return "null"
	case 'f', 't':
		return "boolean"
	case '"':
		return "string"
	case '0':
		return "number"
	case '{':
		return "object"
	case '[':
		return "array"
	default:
		return ""
	}
}
