package convert_test

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/karupanerura/dutil/internal/command"
	"github.com/karupanerura/dutil/internal/command/convert"
)

func TestTableCommand_Run(t *testing.T) {
	t.Parallel()

	t.Run("FromKey", func(t *testing.T) {
		t.Parallel()

		stdin := strings.NewReader(strings.Join([]string{
			`{"kind":"Foo","name":"FooName1"}`,
			`{"kind":"Foo","name":"FooName2"}`,
			`{"kind":"Bar","id":1}`,
			`{"kind":"Bar","id":2}`,
			`{"kind":"Bar","id":3}`,
			`{"kind":"Baz","name":"BazName1","parent":{"kind":"Foo","name":"FooName1"}}`,
			`{"kind":"Baz","name":"BazName2","parent":{"kind":"Foo","name":"FooName1"}}`,
			`{"kind":"Baz","name":"BazName1","parent":{"kind":"Foo","name":"FooName2"}}`,
			`{"kind":"Baz","name":"BazName2","parent":{"kind":"Foo","name":"FooName2"}}`,
		}, "\n"))

		stdout := strings.Builder{}
		cmd := &convert.TableCommand{From: "key"}
		if err := cmd.Run(t.Context(), command.GlobalOptions{Stdin: stdin, Stdout: &stdout}); err != nil {
			t.Fatal(err)
		}

		expected := `+------+----------+
| Kind | Name     |
+------+----------+
| Foo  | FooName1 |
| Foo  | FooName2 |
+------+----------+
+------+----+
| Kind | ID |
+------+----+
| Bar  |  1 |
| Bar  |  2 |
| Bar  |  3 |
+------+----+
+------+----------+------+----------+
| Kind | Name     | Kind | Name     |
+------+----------+------+----------+
| Foo  | FooName1 | Baz  | BazName1 |
| Foo  | FooName1 | Baz  | BazName2 |
| Foo  | FooName2 | Baz  | BazName1 |
| Foo  | FooName2 | Baz  | BazName2 |
+------+----------+------+----------+
`
		if df := cmp.Diff(expected, stdout.String()); df != "" {
			t.Errorf("expected table convert from key: %s", df)
		}
	})

	t.Run("FromKeyChunked", func(t *testing.T) {
		t.Parallel()

		stdin := strings.NewReader(strings.Join([]string{
			`{"kind":"Foo","name":"n1"}`,
			`{"kind":"Foo","name":"n2"}`,
			`{"kind":"Foo","name":"n3"}`,
			`{"kind":"Foo","name":"n4"}`,
			`{"kind":"Foo","name":"n5"}`,
		}, "\n"))

		stdout := strings.Builder{}
		cmd := &convert.TableCommand{From: "key", MaxTableRows: 2}
		if err := cmd.Run(t.Context(), command.GlobalOptions{Stdin: stdin, Stdout: &stdout}); err != nil {
			t.Fatal(err)
		}

		expected := `+------+------+
| Kind | Name |
+------+------+
| Foo  | n1   |
| Foo  | n2   |
+------+------+
+------+------+
| Kind | Name |
+------+------+
| Foo  | n3   |
| Foo  | n4   |
+------+------+
+------+------+
| Kind | Name |
+------+------+
| Foo  | n5   |
+------+------+
`
		if df := cmp.Diff(expected, stdout.String()); df != "" {
			t.Errorf("expected chunked table convert from key: %s", df)
		}
	})

	t.Run("FromKeyWithNamespace", func(t *testing.T) {
		t.Parallel()

		stdin := strings.NewReader(strings.Join([]string{
			`{"kind":"Foo","name":"FooName1","namespace":"ns1"}`,
			`{"kind":"Foo","name":"FooName2","namespace":"ns1"}`,
			`{"kind":"Baz","name":"BazName1","namespace":"ns1","parent":{"kind":"Foo","name":"FooName1","namespace":"ns1"}}`,
			`{"kind":"Baz","name":"BazName2","namespace":"ns1","parent":{"kind":"Foo","name":"FooName2","namespace":"ns1"}}`,
		}, "\n"))

		stdout := strings.Builder{}
		cmd := &convert.TableCommand{From: "key"}
		if err := cmd.Run(t.Context(), command.GlobalOptions{Stdin: stdin, Stdout: &stdout}); err != nil {
			t.Fatal(err)
		}

		expected := `+-----------+------+----------+
| Namespace | Kind | Name     |
+-----------+------+----------+
| ns1       | Foo  | FooName1 |
| ns1       | Foo  | FooName2 |
+-----------+------+----------+
+-----------+------+----------+------+----------+
| Namespace | Kind | Name     | Kind | Name     |
+-----------+------+----------+------+----------+
| ns1       | Foo  | FooName1 | Baz  | BazName1 |
| ns1       | Foo  | FooName2 | Baz  | BazName2 |
+-----------+------+----------+------+----------+
`
		if df := cmp.Diff(expected, stdout.String()); df != "" {
			t.Errorf("expected table convert from namespaced key: %s", df)
		}
	})

	t.Run("FromIncompleteKey", func(t *testing.T) {
		t.Parallel()

		stdin := strings.NewReader(strings.Join([]string{
			`{"kind":"Foo"}`,
			`{"kind":"Bar"}`,
		}, "\n"))

		stdout := strings.Builder{}
		cmd := &convert.TableCommand{From: "key"}
		if err := cmd.Run(t.Context(), command.GlobalOptions{Stdin: stdin, Stdout: &stdout}); err != nil {
			t.Fatal(err)
		}

		expected := `+------+
| Kind |
+------+
| Foo  |
| Bar  |
+------+
`
		if df := cmp.Diff(expected, stdout.String()); df != "" {
			t.Errorf("expected table convert from incomplete key: %s", df)
		}
	})

	t.Run("FromEntityWithNamespacedKey", func(t *testing.T) {
		t.Parallel()

		stdin := strings.NewReader(`{"key":{"kind":"Foo","name":"foo","namespace":"ns1"},"properties":[{"name":"value","type":"string","value":"bar"}]}`)
		stdout := strings.Builder{}
		cmd := &convert.TableCommand{From: "entity"}
		if err := cmd.Run(t.Context(), command.GlobalOptions{Stdin: stdin, Stdout: &stdout}); err != nil {
			t.Fatal(err)
		}

		expected := `+-----------+------+------+-------+
| Namespace | Kind | Name | value |
+-----------+------+------+-------+
| ns1       | Foo  | foo  | bar   |
+-----------+------+------+-------+
`
		if df := cmp.Diff(expected, stdout.String()); df != "" {
			t.Errorf("expected table convert from entity with namespaced key: %s", df)
		}
	})

	t.Run("FromMissingEntity", func(t *testing.T) {
		t.Parallel()

		stdin := strings.NewReader("null\n")
		stdout := strings.Builder{}
		cmd := &convert.TableCommand{From: "entity"}
		if err := cmd.Run(t.Context(), command.GlobalOptions{Stdin: stdin, Stdout: &stdout}); err != nil {
			t.Fatal(err)
		}

		if df := cmp.Diff("", stdout.String()); df != "" {
			t.Errorf("expected missing entity to be skipped: %s", df)
		}
	})

	t.Run("FromEntityWithKeylessEmbeddedEntity", func(t *testing.T) {
		t.Parallel()

		stdin := strings.NewReader(`{"key":{"kind":"Foo","name":"foo"},"properties":[{"name":"child","type":"entity","value":[{"name":"value","type":"string","value":"bar"}]}]}`)
		stdout := strings.Builder{}
		cmd := &convert.TableCommand{From: "entity"}
		if err := cmd.Run(t.Context(), command.GlobalOptions{Stdin: stdin, Stdout: &stdout}); err != nil {
			t.Fatal(err)
		}

		expected := `+------+------+-------------+
| Kind | Name | child.value |
+------+------+-------------+
| Foo  | foo  | bar         |
+------+------+-------------+
`
		if df := cmp.Diff(expected, stdout.String()); df != "" {
			t.Errorf("expected table convert from keyless embedded entity: %s", df)
		}
	})

	t.Run("FromEntityWithNestedEmbeddedEntities", func(t *testing.T) {
		t.Parallel()

		stdin := strings.NewReader(`{"key":{"kind":"Foo","name":"foo"},"properties":[{"name":"a","type":"entity","value":[{"name":"b","type":"entity","value":[{"name":"c","type":"string","value":"deep"}]}]}]}`)
		stdout := strings.Builder{}
		cmd := &convert.TableCommand{From: "entity"}
		if err := cmd.Run(t.Context(), command.GlobalOptions{Stdin: stdin, Stdout: &stdout}); err != nil {
			t.Fatal(err)
		}

		expected := `+------+------+-------+
| Kind | Name | a.b.c |
+------+------+-------+
| Foo  | foo  | deep  |
+------+------+-------+
`
		if df := cmp.Diff(expected, stdout.String()); df != "" {
			t.Errorf("expected table convert from nested embedded entities: %s", df)
		}
	})

	t.Run("FromEntityWithArrayOfEmbeddedEntities", func(t *testing.T) {
		t.Parallel()

		stdin := strings.NewReader(`{"key":{"kind":"Foo","name":"foo"},"properties":[{"name":"arr","type":"array","value":[{"type":"entity","value":[{"name":"v","type":"string","value":"x"}]},{"type":"entity","value":[{"name":"v","type":"string","value":"y"}]}]}]}`)
		stdout := strings.Builder{}
		cmd := &convert.TableCommand{From: "entity"}
		if err := cmd.Run(t.Context(), command.GlobalOptions{Stdin: stdin, Stdout: &stdout}); err != nil {
			t.Fatal(err)
		}

		expected := `+------+------+----------+----------+
| Kind | Name | arr[0].v | arr[1].v |
+------+------+----------+----------+
| Foo  | foo  | x        | y        |
+------+------+----------+----------+
`
		if df := cmp.Diff(expected, stdout.String()); df != "" {
			t.Errorf("expected table convert from array of embedded entities: %s", df)
		}
	})

	t.Run("FromEntityWithKeyedEmbeddedEntity", func(t *testing.T) {
		t.Parallel()

		stdin := strings.NewReader(`{"key":{"kind":"Foo","name":"foo"},"properties":[{"name":"child","type":"entity","value":{"key":{"kind":"Child","name":"child-key"},"properties":[{"name":"value","type":"string","value":"bar"}]}}]}`)
		stdout := strings.Builder{}
		cmd := &convert.TableCommand{From: "entity"}
		if err := cmd.Run(t.Context(), command.GlobalOptions{Stdin: stdin, Stdout: &stdout}); err != nil {
			t.Fatal(err)
		}

		expected := `+------+------+------------------------+-------------+
| Kind | Name | child.__key__          | child.value |
+------+------+------------------------+-------------+
| Foo  | foo  | KEY(Child,"child-key") | bar         |
+------+------+------------------------+-------------+
`
		if df := cmp.Diff(expected, stdout.String()); df != "" {
			t.Errorf("expected table convert from keyed embedded entity: %s", df)
		}
	})

	t.Run("FromEntityWithEveryValueType", func(t *testing.T) {
		t.Parallel()

		stdin := strings.NewReader(`{"key":{"kind":"Foo","name":"foo"},"properties":[` +
			`{"name":"a","type":"array","value":[{"type":"int","value":1},{"type":"null","value":null}]},` +
			`{"name":"b","type":"blob","value":"aGk="},` +
			`{"name":"c","type":"bool","value":true},` +
			`{"name":"d","type":"timestamp","value":"2024-01-02T03:04:05Z"},` +
			`{"name":"e","type":"float","value":1.5},` +
			`{"name":"f","type":"geo","value":{"lat":1,"lng":2}},` +
			`{"name":"g","type":"int","value":-5},` +
			`{"name":"h","type":"key","value":{"kind":"Bar","id":1,"namespace":"ns1"}},` +
			`{"name":"i","type":"null","value":null},` +
			`{"name":"j","type":"string","value":"s"}` +
			`]}`)
		stdout := strings.Builder{}
		cmd := &convert.TableCommand{From: "entity"}
		if err := cmd.Run(t.Context(), command.GlobalOptions{Stdin: stdin, Stdout: &stdout}); err != nil {
			t.Fatal(err)
		}

		expected := `+------+------+------+------+----------+------+-------------------------------+-----+-----------------------------------+----+----------------------------+------+---+
| Kind | Name | a[0] | a[1] |        b |    c |                             d |   e |                                 f | g  | h                          | i    | j |
+------+------+------+------+----------+------+-------------------------------+-----+-----------------------------------+----+----------------------------+------+---+
| Foo  | foo  |    1 | NULL | b64"aGk" | true | 2024-01-02 03:04:05 +0000 UTC | 1.5 | geo(lat: 1.000000, lng: 2.000000) | -5 | KEY(NAMESPACE("ns1")Bar,1) | NULL | s |
+------+------+------+------+----------+------+-------------------------------+-----+-----------------------------------+----+----------------------------+------+---+
`
		if df := cmp.Diff(expected, stdout.String()); df != "" {
			t.Errorf("expected table convert from entity with every value type: %s", df)
		}
	})

	t.Run("FromEntityWithoutKey", func(t *testing.T) {
		t.Parallel()

		stdin := strings.NewReader(`{"key":null,"properties":[{"name":"value","type":"string","value":"bar"}]}` + "\n" + `{"properties":[{"name":"value","type":"string","value":"baz"}]}`)
		stdout := strings.Builder{}
		cmd := &convert.TableCommand{From: "entity"}
		if err := cmd.Run(t.Context(), command.GlobalOptions{Stdin: stdin, Stdout: &stdout}); err != nil {
			t.Fatal(err)
		}

		expected := `+-------+
| value |
+-------+
| bar   |
| baz   |
+-------+
`
		if df := cmp.Diff(expected, stdout.String()); df != "" {
			t.Errorf("expected table convert from entity without key: %s", df)
		}
	})
}

func TestTableCommand_Run_InvalidInput(t *testing.T) {
	t.Parallel()

	const validEntity = `{"key":{"kind":"Foo","name":"foo"},"properties":[{"name":"value","type":"string","value":"bar"}]}`
	tests := []struct {
		name  string
		from  string
		input string
		want  string
	}{
		{
			name:  "entity value of the wrong type",
			from:  "entity",
			input: validEntity + "\n" + `{"key":{"kind":"Foo","name":"foo"},"properties":[{"name":"value","type":"array","value":[{"type":"int","value":"bar"}]}]}`,
			want:  "record 2, properties[0].value[0].value: expected integer, got string",
		},
		{
			name:  "entity value that is null instead of a zero value",
			from:  "entity",
			input: `{"key":{"kind":"Foo","name":"foo"},"properties":[{"name":"value","type":"key","value":null}]}`,
			want:  "record 1, properties[0].value: must not be null",
		},
		{
			name:  "entity with a duplicate member name",
			from:  "entity",
			input: `{"key":{"kind":"Foo","name":"foo"},"key":{"kind":"Bar","name":"bar"}}`,
			want:  `record 1, offset 35: duplicate object member name "key"`,
		},
		{
			name:  "truncated entity",
			from:  "entity",
			input: validEntity + "\n" + `{"key":`,
			want:  "record 2, offset 105: unexpected EOF",
		},
		{
			name:  "null key",
			from:  "key",
			input: `{"kind":"Foo","name":"foo"}` + "\n" + `null`,
			want:  "record 2: expected key object, got null",
		},
		{
			name:  "key field of the wrong type",
			from:  "key",
			input: `{"kind":"Foo","name":"foo"}` + "\n" + `{"kind":"Foo","id":"1"}`,
			want:  "record 2, id: expected integer, got string",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			stdout := strings.Builder{}
			cmd := &convert.TableCommand{From: tt.from}
			err := cmd.Run(t.Context(), command.GlobalOptions{Stdin: strings.NewReader(tt.input), Stdout: &stdout})
			if err == nil {
				t.Fatalf("Run() succeeded with output %q, want an error", stdout.String())
			}
			if df := cmp.Diff(tt.want, err.Error()); df != "" {
				t.Errorf("unexpected error (-want +got):\n%s", df)
			}
		})
	}
}
