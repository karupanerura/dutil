package convert_test

import (
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/karupanerura/dutil/internal/command"
	"github.com/karupanerura/dutil/internal/command/convert"
	"github.com/karupanerura/dutil/internal/datastore"
)

func TestKeyCommand_Run(t *testing.T) {
	t.Parallel()

	for _, from := range []string{"json", "gql", "encoded", "proto"} {

		input := getExpected(from)
		t.Run("From"+strings.ToUpper(from), func(t *testing.T) {
			t.Parallel()

			for _, to := range []string{"json", "gql", "encoded", "proto"} {

				t.Run("To"+strings.ToUpper(to), func(t *testing.T) {
					t.Parallel()
					stdin := strings.NewReader(input)
					expected := getExpected(to)

					stdout := strings.Builder{}
					cmd := &convert.KeyCommand{From: from, To: to}
					if err := cmd.Run(t.Context(), command.GlobalOptions{Stdin: stdin, Stdout: &stdout}); err != nil {
						t.Fatal(err)
					}

					assertKeyOutput(t, to, expected, stdout.String())
				})
			}
		})

		t.Run("AutoFrom"+strings.ToUpper(from), func(t *testing.T) {
			t.Parallel()

			for _, to := range []string{"json", "gql", "encoded", "proto"} {
				t.Run("To"+strings.ToUpper(to), func(t *testing.T) {
					t.Parallel()

					stdin := strings.NewReader(input)
					expected := getExpected(to)

					stdout := strings.Builder{}
					cmd := &convert.KeyCommand{From: "auto", To: to}
					if err := cmd.Run(t.Context(), command.GlobalOptions{Stdin: stdin, Stdout: &stdout}); err != nil {
						t.Fatal(err)
					}

					assertKeyOutput(t, to, expected, stdout.String())
				})
			}
		})
	}
}

func TestKeyCommand_Run_AutoFormatWithLeadingWhitespace(t *testing.T) {
	t.Parallel()

	// Detection used to inspect exactly the first four raw bytes, so leading
	// whitespace broke JSON/GQL/proto detection entirely.
	for _, from := range []string{"json", "gql", "encoded", "proto"} {
		t.Run("From"+strings.ToUpper(from), func(t *testing.T) {
			t.Parallel()

			stdin := strings.NewReader("\n\t  " + getExpected(from))
			expected := getExpected("json")

			stdout := strings.Builder{}
			cmd := &convert.KeyCommand{From: "auto", To: "json"}
			if err := cmd.Run(t.Context(), command.GlobalOptions{Stdin: stdin, Stdout: &stdout}); err != nil {
				t.Fatal(err)
			}

			assertKeyOutput(t, "json", expected, stdout.String())
		})
	}
}

func TestKeyCommand_Run_AutoFormatKeepsJSONErrorOffsets(t *testing.T) {
	t.Parallel()

	// Detection skips leading whitespace, which must still count in the byte
	// offset of a JSON syntax error.
	const whitespace = "\n\t  \r\n"
	const input = whitespace + `{"kind":"foo","id":1}` + "\n" + `{"kind":"foo","id":!}`
	want := fmt.Sprintf("record 2, offset %d: invalid character '!' at start of value", strings.Index(input, "!"))

	for _, from := range []string{"json", "auto"} {
		t.Run("From"+strings.ToUpper(from), func(t *testing.T) {
			t.Parallel()

			cmd := &convert.KeyCommand{From: from, To: "json"}
			err := cmd.Run(t.Context(), command.GlobalOptions{Stdin: strings.NewReader(input), Stdout: &strings.Builder{}})
			if err == nil || err.Error() != want {
				t.Errorf("Run() error = %v, want %q", err, want)
			}
		})
	}
}

func TestKeyCommand_Run_NamespaceOverride(t *testing.T) {
	t.Parallel()

	for _, from := range []string{"json", "gql", "encoded", "proto"} {
		input := getExpected(from)
		t.Run("From"+strings.ToUpper(from), func(t *testing.T) {
			t.Parallel()

			for _, to := range []string{"json", "gql", "encoded", "proto"} {
				t.Run("To"+strings.ToUpper(to), func(t *testing.T) {
					t.Parallel()
					stdin := strings.NewReader(input)
					expected := getExpectedWithNamespace(to)

					stdout := strings.Builder{}
					cmd := &convert.KeyCommand{From: from, To: to, Namespace: "ns1"}
					if err := cmd.Run(t.Context(), command.GlobalOptions{Stdin: stdin, Stdout: &stdout}); err != nil {
						t.Fatal(err)
					}

					assertKeyOutput(t, to, expected, stdout.String())
				})
			}
		})
	}

	// The cloud SDK's Encode reads the namespace from the root ancestor, so a
	// leaf-only override used to vanish from encoded output of multi-level
	// keys. Decode the encoded output and assert every level carries the
	// override.
	t.Run("EncodedOutputKeepsNamespaceOnAncestors", func(t *testing.T) {
		t.Parallel()

		stdin := strings.NewReader(`{"kind":"Baz","name":"BazName2","parent":{"kind":"Foo","name":"FooName2"}}`)
		stdout := strings.Builder{}
		cmd := &convert.KeyCommand{From: "json", To: "encoded", Namespace: "ns1"}
		if err := cmd.Run(t.Context(), command.GlobalOptions{Stdin: stdin, Stdout: &stdout}); err != nil {
			t.Fatal(err)
		}

		key, err := datastore.DecodeKey(strings.TrimSuffix(stdout.String(), "\n"))
		if err != nil {
			t.Fatalf("encoded output is not decodable: %v", err)
		}
		if key.Namespace != "ns1" {
			t.Errorf("leaf namespace = %q, want %q", key.Namespace, "ns1")
		}
		if key.Parent == nil {
			t.Fatal("parent key is missing")
		}
		if key.Parent.Namespace != "ns1" {
			t.Errorf("parent namespace = %q, want %q", key.Parent.Namespace, "ns1")
		}
	})
}

func TestKeyCommand_Run_LongRecords(t *testing.T) {
	t.Parallel()

	// Records longer than bufio.Reader's default 4096-byte buffer used to be
	// silently split by ReadLine's ignored isPrefix flag.
	longName := strings.Repeat("a", 6000)
	key := &datastore.Key{Kind: "Foo", Name: longName}
	expected := `{"kind":"Foo","name":"` + longName + `"}`

	inputs := map[string]string{
		"gql":     `KEY(Foo,"` + longName + `")`,
		"encoded": key.ToDatastore().Encode(),
		"proto":   key.ToProtoEncoded(),
	}
	for from, input := range inputs {
		if len(input) <= 4096 {
			t.Fatalf("%s fixture is only %d bytes; it must exceed the 4096-byte buffer", from, len(input))
		}
		t.Run("From"+strings.ToUpper(from), func(t *testing.T) {
			t.Parallel()

			stdin := strings.NewReader(input + "\n")
			stdout := strings.Builder{}
			cmd := &convert.KeyCommand{From: from, To: "json"}
			if err := cmd.Run(t.Context(), command.GlobalOptions{Stdin: stdin, Stdout: &stdout}); err != nil {
				t.Fatal(err)
			}

			assertKeyOutput(t, "json", expected, stdout.String())
		})
	}

	t.Run("CRLFAndMissingFinalNewline", func(t *testing.T) {
		t.Parallel()

		gql := inputs["gql"]
		stdin := strings.NewReader(gql + "\r\n" + gql) // no trailing newline
		stdout := strings.Builder{}
		cmd := &convert.KeyCommand{From: "gql", To: "json"}
		if err := cmd.Run(t.Context(), command.GlobalOptions{Stdin: stdin, Stdout: &stdout}); err != nil {
			t.Fatal(err)
		}

		assertKeyOutput(t, "json", expected+"\n"+expected, stdout.String())
	})
}

func TestKeyCommand_Run_RejectsEmptyKeys(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		cmd     convert.KeyCommand
		input   string
		wantMsg string
	}{
		{
			name:    "empty proto key",
			cmd:     convert.KeyCommand{From: "proto", To: "json"},
			input:   url.QueryEscape(`partition_id: { namespace_id: "ns1" }`) + "\n",
			wantMsg: "empty path",
		},
		{
			name:    "blank proto line",
			cmd:     convert.KeyCommand{From: "proto", To: "json"},
			input:   "\n",
			wantMsg: "empty path",
		},
		{
			name:    "JSON null key",
			cmd:     convert.KeyCommand{From: "json", To: "json"},
			input:   "null\n",
			wantMsg: "null",
		},
		{
			name:    "JSON null key with gql output",
			cmd:     convert.KeyCommand{From: "json", To: "gql"},
			input:   "null\n",
			wantMsg: "null",
		},
		{
			name:    "JSON null key with namespace override",
			cmd:     convert.KeyCommand{From: "json", To: "json", Namespace: "ns1"},
			input:   "null\n",
			wantMsg: "null",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var stdout strings.Builder
			err := tt.cmd.Run(t.Context(), command.GlobalOptions{
				Stdin:  strings.NewReader(tt.input),
				Stdout: &stdout,
			})
			if err == nil {
				t.Fatalf("Run() = nil, want an error; output %q", stdout.String())
			}
			if !strings.Contains(err.Error(), tt.wantMsg) {
				t.Errorf("Run() error = %q, want it to contain %q", err, tt.wantMsg)
			}
			if stdout.Len() != 0 {
				t.Errorf("Run() wrote %q, want no output", stdout.String())
			}
		})
	}
}

func TestKeyCommand_Run_AutoFormatRejectsIncompleteDetectionPrefix(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		wantErr error
	}{
		{
			name:    "empty input",
			input:   "",
			wantErr: io.EOF,
		},
		{
			name:    "short input",
			input:   "abc",
			wantErr: io.ErrUnexpectedEOF,
		},
		{
			name:    "whitespace only",
			input:   " \t\r\n",
			wantErr: io.EOF,
		},
		{
			name:    "whitespace then short input",
			input:   "  ab",
			wantErr: io.ErrUnexpectedEOF,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var stdout strings.Builder
			cmd := &convert.KeyCommand{From: "auto", To: "encoded"}
			err := cmd.Run(t.Context(), command.GlobalOptions{
				Stdin:  strings.NewReader(tt.input),
				Stdout: &stdout,
			})
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Run() error = %v, want an error wrapping %v", err, tt.wantErr)
			}
			if !strings.Contains(err.Error(), "detect key format") {
				t.Errorf("Run() error = %q, want a clear format detection error", err)
			}
			if stdout.Len() != 0 {
				t.Errorf("Run() wrote %q, want no output", stdout.String())
			}
		})
	}
}

func getExpected(format string) string {
	switch format {
	case "gql":
		return strings.Join([]string{
			`KEY(Foo,"FooName1")`,
			`KEY(Bar,1)`,
			`KEY(Foo,"FooName2",Baz,"BazName2")`,
		}, "\n")
	case "json":
		return strings.Join([]string{
			`{"kind":"Foo","name":"FooName1"}`,
			`{"kind":"Bar","id":1}`,
			`{"kind":"Baz","name":"BazName2","parent":{"kind":"Foo","name":"FooName2"}}`,
		}, "\n")
	case "encoded":
		return strings.Join([]string{
			"Eg8KA0ZvbxoIRm9vTmFtZTE",
			"EgcKA0JhchAB",
			"Eg8KA0ZvbxoIRm9vTmFtZTISDwoDQmF6GghCYXpOYW1lMg",
		}, "\n")
	case "proto":
		return strings.Join([]string{
			"path%3A+%7B%0A++kind%3A+%22Foo%22%0A++name%3A+%22FooName1%22%0A%7D%0A",
			"path%3A+%7B%0A++kind%3A+%22Bar%22%0A++id%3A+1%0A%7D%0A",
			"path%3A+%7B%0A++kind%3A+%22Foo%22%0A++name%3A+%22FooName2%22%0A%7D%0Apath%3A+%7B%0A++kind%3A+%22Baz%22%0A++name%3A+%22BazName2%22%0A%7D%0A",
		}, "\n")
	default:
		panic("unknown format: " + format)
	}
}

// getExpectedWithNamespace returns the same keys as getExpected with the
// namespace "ns1" applied to every level of each key path.
func getExpectedWithNamespace(format string) string {
	switch format {
	case "gql":
		return strings.Join([]string{
			`KEY(NAMESPACE("ns1")Foo,"FooName1")`,
			`KEY(NAMESPACE("ns1")Bar,1)`,
			`KEY(NAMESPACE("ns1")Foo,"FooName2",Baz,"BazName2")`,
		}, "\n")
	case "json":
		return strings.Join([]string{
			`{"kind":"Foo","name":"FooName1","namespace":"ns1"}`,
			`{"kind":"Bar","id":1,"namespace":"ns1"}`,
			`{"kind":"Baz","name":"BazName2","parent":{"kind":"Foo","name":"FooName2","namespace":"ns1"},"namespace":"ns1"}`,
		}, "\n")
	case "encoded":
		return strings.Join([]string{
			"CgUiA25zMRIPCgNGb28aCEZvb05hbWUx",
			"CgUiA25zMRIHCgNCYXIQAQ",
			"CgUiA25zMRIPCgNGb28aCEZvb05hbWUyEg8KA0JhehoIQmF6TmFtZTI",
		}, "\n")
	case "proto":
		return strings.Join([]string{
			"partition_id%3A+%7B%0A++namespace_id%3A+%22ns1%22%0A%7D%0Apath%3A+%7B%0A++kind%3A+%22Foo%22%0A++name%3A+%22FooName1%22%0A%7D%0A",
			"partition_id%3A+%7B%0A++namespace_id%3A+%22ns1%22%0A%7D%0Apath%3A+%7B%0A++kind%3A+%22Bar%22%0A++id%3A+1%0A%7D%0A",
			"partition_id%3A+%7B%0A++namespace_id%3A+%22ns1%22%0A%7D%0Apath%3A+%7B%0A++kind%3A+%22Foo%22%0A++name%3A+%22FooName2%22%0A%7D%0Apath%3A+%7B%0A++kind%3A+%22Baz%22%0A++name%3A+%22BazName2%22%0A%7D%0A",
		}, "\n")
	default:
		panic("unknown format: " + format)
	}
}

func assertKeyOutput(t *testing.T, format, expected, actual string) {
	t.Helper()

	if !strings.HasSuffix(actual, "\n") {
		t.Fatal("key output does not end with a newline")
	}
	actual = strings.TrimSuffix(actual, "\n")
	if format != "proto" {
		if df := cmp.Diff(expected, actual); df != "" {
			t.Errorf("unexpected key output (-want +got):\n%s", df)
		}
		return
	}

	expectedLines := strings.Split(expected, "\n")
	actualLines := strings.Split(actual, "\n")
	if len(actualLines) != len(expectedLines) {
		t.Fatalf("unexpected number of proto keys: got %d, want %d", len(actualLines), len(expectedLines))
	}

	for i := range expectedLines {
		assertProtoKey(t, i, expectedLines[i], actualLines[i])
	}
}

func assertProtoKey(t *testing.T, line int, expected, actual string) {
	t.Helper()

	decoded, err := url.QueryUnescape(actual)
	if err != nil {
		t.Fatalf("proto key line %d is not valid query encoding: %v", line+1, err)
	}
	if reencoded := url.QueryEscape(decoded); reencoded != actual {
		t.Errorf("proto key line %d is not canonically query encoded: got %q, want %q", line+1, actual, reencoded)
	}

	want, err := datastore.ParseEncodedProtoKey(expected)
	if err != nil {
		t.Fatalf("invalid expected proto key on line %d: %v", line+1, err)
	}
	got, err := datastore.ParseEncodedProtoKey(actual)
	if err != nil {
		t.Fatalf("invalid proto key output on line %d: %v", line+1, err)
	}
	if df := cmp.Diff(want, got); df != "" {
		t.Errorf("unexpected proto key on line %d (-want +got):\n%s", line+1, df)
	}
}
