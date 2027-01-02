package convert

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/karupanerura/dutil/internal/command"
	"github.com/karupanerura/dutil/internal/datastore"
	"github.com/karupanerura/dutil/internal/parser"
)

type KeyCommand struct {
	From      string `name:"from" enum:"json,gql,encoded,proto,auto" default:"auto" help:"Source key format"`
	To        string `name:"to" enum:"json,gql,encoded,proto" default:"encoded" help:"Result key format"`
	Namespace string `short:"n" name:"namespace" help:"Override Cloud Datastore namespace for the whole key path (empty value is ignored)" optional:""`
}

func (r *KeyCommand) Run(ctx context.Context, opts command.GlobalOptions) error {
	reader, err := newKeyReader(r.From, opts.Stdin)
	if err != nil {
		return err
	}
	writer := newKeyWriter(r.To, opts.Stdout)
	for {
		key, err := reader.Read()
		if err == io.EOF {
			return writer.Flush()
		} else if err != nil {
			return err
		}

		// override namespace
		if r.Namespace != "" {
			key.SetNamespace(r.Namespace)
		}

		err = writer.Write(key)
		if err != nil {
			return err
		}
	}
}

type keyReader interface {
	Read() (*datastore.Key, error)
}

func newKeyReader(format string, reader io.Reader) (keyReader, error) {
	switch format {
	case "json":
		return &jsonKeyReader{decoder: datastore.NewJSONDecoder(reader)}, nil
	case "gql":
		return &gqlKeyReader{reader: bufio.NewReader(reader), keyParser: &parser.KeyParser{}}, nil
	case "encoded":
		return &encodedKeyReader{reader: bufio.NewReader(reader)}, nil
	case "proto":
		return &protoKeyReader{reader: bufio.NewReader(reader)}, nil
	case "auto":
		format, reader, err := detectFormat(reader)
		if err != nil {
			return nil, fmt.Errorf("detect key format: %w", err)
		}
		return newKeyReader(format, reader)
	default:
		panic("unknown format:" + format)
	}
}

// detectFormat inspects the first four significant bytes of the stream to
// decide the key format. Leading whitespace (spaces, tabs, CR, LF) is skipped
// and consumed so the downstream reader starts at the first record. Whitespace
// after the stream head is, as before, the per-format parser's business.
//
// JSON is the exception: its errors carry byte offsets into the stream, so the
// JSON reader gets as many spaces as were skipped in front of the first record.
func detectFormat(reader io.Reader) (string, io.Reader, error) {
	br := bufio.NewReader(reader)
	var skipped int64
	for {
		b, err := br.ReadByte()
		if err != nil {
			// Whitespace-only input has no record, like empty input: io.EOF.
			return "", nil, err
		}
		if b != ' ' && b != '\t' && b != '\r' && b != '\n' {
			if err := br.UnreadByte(); err != nil {
				return "", nil, err
			}
			break
		}
		skipped++
	}

	var buffer [4]byte
	if _, err := io.ReadFull(br, buffer[:]); err != nil {
		return "", nil, err
	}

	header := string(buffer[:])
	if header[0] == '{' {
		return "json", io.MultiReader(io.LimitReader(spaces{}, skipped), strings.NewReader(header), br), nil
	}
	if header[3] == '(' {
		return "gql", io.MultiReader(strings.NewReader(header), br), nil
	}
	if header[0] == 'p' && header[1] == 'a' && ((header[2] == 'r' && header[3] == 't') || (header[2] == 't' && header[3] == 'h')) {
		return "proto", io.MultiReader(strings.NewReader(header), br), nil
	}
	return "encoded", io.MultiReader(strings.NewReader(header), br), nil
}

// spaces is an endless stream of spaces.
type spaces struct{}

func (spaces) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = ' '
	}
	return len(p), nil
}

type jsonKeyReader struct {
	decoder *datastore.JSONDecoder
}

func (r *jsonKeyReader) Read() (*datastore.Key, error) {
	var key *datastore.Key
	if err := r.decoder.Decode(&key); err != nil {
		return nil, err
	}
	if key == nil {
		// A JSON null would otherwise flow through as a nil key and either
		// serialize as literal null or crash the other writers.
		return nil, r.decoder.RecordError(errors.New("expected key object, got null"))
	}
	return key, nil
}

// readFullLine reads the next newline-terminated record without truncating
// records longer than the bufio.Reader's internal buffer, unlike ReadLine.
// The trailing "\n" or "\r\n" is stripped. A final unterminated record is
// returned with a nil error; the following call reports io.EOF.
func readFullLine(reader *bufio.Reader) ([]byte, error) {
	line, err := reader.ReadBytes('\n')
	if err != nil && (len(line) == 0 || !errors.Is(err, io.EOF)) {
		return nil, err
	}
	line = bytes.TrimSuffix(line, []byte{'\n'})
	line = bytes.TrimSuffix(line, []byte{'\r'})
	return line, nil
}

type gqlKeyReader struct {
	reader    *bufio.Reader
	keyParser *parser.KeyParser
}

func (r *gqlKeyReader) Read() (*datastore.Key, error) {
	line, err := readFullLine(r.reader)
	if err != nil {
		return nil, err
	}
	return r.keyParser.ParseKey(string(line))
}

type encodedKeyReader struct {
	reader *bufio.Reader
}

func (r *encodedKeyReader) Read() (*datastore.Key, error) {
	line, err := readFullLine(r.reader)
	if err != nil {
		return nil, err
	}
	return datastore.DecodeKey(string(line))
}

type protoKeyReader struct {
	reader *bufio.Reader
}

func (r *protoKeyReader) Read() (*datastore.Key, error) {
	line, err := readFullLine(r.reader)
	if err != nil {
		return nil, err
	}
	return datastore.ParseEncodedProtoKey(string(line))
}

type keyWriter interface {
	Write(*datastore.Key) error
	Flush() error
}

func newKeyWriter(format string, writer io.Writer) keyWriter {
	switch format {
	case "json":
		return &jsonKeyWriter{encoder: json.NewEncoder(writer)}
	case "gql":
		return &gqlKeyWriter{writer: bufio.NewWriter(writer)}
	case "encoded":
		return &encodedKeyWriter{writer: bufio.NewWriter(writer)}
	case "proto":
		return &protoKeyWriter{writer: bufio.NewWriter(writer)}
	default:
		panic("unknown format: " + format)
	}
}

type jsonKeyWriter struct {
	encoder *json.Encoder
}

func (w *jsonKeyWriter) Write(key *datastore.Key) error {
	return w.encoder.Encode(key)
}

func (w *jsonKeyWriter) Flush() error {
	return nil
}

type ioByteStringWriter interface {
	io.Writer
	io.ByteWriter
}

type gqlKeyWriter struct {
	writer *bufio.Writer
}

func (w *gqlKeyWriter) Write(key *datastore.Key) error {
	_, err := w.writer.WriteString(key.String())
	if err != nil {
		return err
	}
	return w.writer.WriteByte('\n')
}

func (w *gqlKeyWriter) Flush() error {
	return w.writer.Flush()
}

type encodedKeyWriter struct {
	writer *bufio.Writer
}

func (w *encodedKeyWriter) Write(key *datastore.Key) error {
	_, err := w.writer.WriteString(key.ToDatastore().Encode())
	if err != nil {
		return err
	}
	return w.writer.WriteByte('\n')
}

func (w *encodedKeyWriter) Flush() error {
	return w.writer.Flush()
}

type protoKeyWriter struct {
	writer *bufio.Writer
}

func (w *protoKeyWriter) Write(key *datastore.Key) error {
	_, err := w.writer.WriteString(key.ToProtoEncoded())
	if err != nil {
		return err
	}
	return w.writer.WriteByte('\n')
}

func (w *protoKeyWriter) Flush() error {
	return w.writer.Flush()
}
