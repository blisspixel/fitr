// Package strictjson rejects ambiguous JSON before a value reaches a typed
// decoder. The standard library intentionally accepts duplicate object names
// and keeps the last value, but different JSON consumers need not agree on
// that interpretation. Decision-grade inputs and receipts must have one
// unambiguous meaning.
package strictjson

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
)

const maxNestingDepth = 1000

// Validate accepts exactly one JSON value and rejects duplicate object names
// at every nesting level. Object names are compared after JSON unescaping, so
// equivalent spellings cannot bypass duplicate detection.
func Validate(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if err := scanValue(dec, 0); err != nil {
		return err
	}
	if _, err := dec.Token(); err != io.EOF {
		if err == nil {
			return errors.New("content after the JSON value")
		}
		return err
	}
	return nil
}

// Unmarshal is json.Unmarshal with duplicate-name and single-value checks.
func Unmarshal(data []byte, into any) error {
	if err := Validate(data); err != nil {
		return err
	}
	return json.Unmarshal(data, into)
}

func scanValue(dec *json.Decoder, depth int) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	delim, composite := tok.(json.Delim)
	if !composite {
		return nil
	}
	if depth >= maxNestingDepth {
		return fmt.Errorf("JSON nesting exceeds %d levels", maxNestingDepth)
	}

	switch delim {
	case '{':
		return scanObject(dec, depth)
	case '[':
		return scanArray(dec, depth)
	default:
		return fmt.Errorf("unexpected JSON delimiter %q", delim)
	}
}

func scanObject(dec *json.Decoder, depth int) error {
	seen := make(map[string]struct{})
	for dec.More() {
		nameToken, err := dec.Token()
		if err != nil {
			return err
		}
		name, ok := nameToken.(string)
		if !ok {
			return fmt.Errorf("JSON object name has type %T", nameToken)
		}
		if _, duplicate := seen[name]; duplicate {
			return fmt.Errorf("duplicate JSON object name %q", name)
		}
		seen[name] = struct{}{}
		if err := scanNestedValue(dec, depth); err != nil {
			return err
		}
	}
	return consumeClosing(dec, '}')
}

func scanArray(dec *json.Decoder, depth int) error {
	for dec.More() {
		if err := scanNestedValue(dec, depth); err != nil {
			return err
		}
	}
	return consumeClosing(dec, ']')
}

func scanNestedValue(dec *json.Decoder, depth int) error {
	err := scanValue(dec, depth+1)
	if errors.Is(err, io.EOF) {
		return io.ErrUnexpectedEOF
	}
	return err
}

func consumeClosing(dec *json.Decoder, want json.Delim) error {
	tok, err := dec.Token()
	if err == io.EOF {
		return io.ErrUnexpectedEOF
	}
	if err != nil {
		return err
	}
	if tok != want {
		return fmt.Errorf("unexpected JSON delimiter %v, want %q", tok, want)
	}
	return nil
}

// UnmarshalExact requires the field names, presence and value types of
// the round-tripped Go value, independent of key order and whitespace.
// Use only on bounded documents whose format defines omission explicitly.
// Callers must discard the destination on any error.
func UnmarshalExact(data []byte, into any) error {
	if err := Validate(data); err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(into); err != nil {
		return err
	}
	canonical, err := json.Marshal(into)
	if err != nil {
		return err
	}
	var supplied, expected any
	for _, item := range []struct {
		data []byte
		into *any
	}{{data, &supplied}, {canonical, &expected}} {
		decoder := json.NewDecoder(bytes.NewReader(item.data))
		decoder.UseNumber()
		if err := decoder.Decode(item.into); err != nil {
			return err
		}
	}
	if !reflect.DeepEqual(supplied, expected) {
		return errors.New("JSON contains missing, noncanonical or case-aliased fields")
	}
	return nil
}
