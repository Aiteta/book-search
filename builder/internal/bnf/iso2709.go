// Package bnf reads the BnF "BNF Livres" UNIMARC files (ISO 2709, UTF-8) and turns each record
// into a flat Edition for the staging table bnf_editions.
package bnf

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"strconv"
)

// ISO 2709 separators.
const (
	recordTerminator = 0x1d
	fieldTerminator  = 0x1e
	subfieldDelim    = 0x1f
)

// Subfield is one $code value pair.
type Subfield struct {
	Code  byte
	Value string
}

// Field is a control field (tag < 010, Data set) or a data field (indicators + subfields).
type Field struct {
	Tag        string
	Ind1, Ind2 byte
	Data       string
	Subfields  []Subfield
}

// Sub returns the first value of subfield code, or "".
func (f *Field) Sub(code byte) string {
	for _, s := range f.Subfields {
		if s.Code == code {
			return s.Value
		}
	}
	return ""
}

// Subs returns every value of subfield code.
func (f *Field) Subs(code byte) []string {
	var out []string
	for _, s := range f.Subfields {
		if s.Code == code {
			out = append(out, s.Value)
		}
	}
	return out
}

// Record is one parsed ISO 2709 record.
type Record struct {
	Leader string
	Fields []Field
}

// All returns every field with this tag, in record order.
func (r *Record) All(tag string) []*Field {
	var out []*Field
	for i := range r.Fields {
		if r.Fields[i].Tag == tag {
			out = append(out, &r.Fields[i])
		}
	}
	return out
}

// First returns the first field with this tag, or nil.
func (r *Record) First(tag string) *Field {
	for i := range r.Fields {
		if r.Fields[i].Tag == tag {
			return &r.Fields[i]
		}
	}
	return nil
}

// ErrSkip is wrapped by parse errors: the record is malformed and was skipped, reading can go on.
var ErrSkip = errors.New("malformed record")

// Reader reads ISO 2709 records one at a time from a stream.
type Reader struct {
	br  *bufio.Reader
	Pos int64 // byte offset of the next record
}

// NewReader wraps r.
func NewReader(r io.Reader) *Reader {
	return &Reader{br: bufio.NewReaderSize(r, 1<<20)}
}

// Next returns the next record. It returns io.EOF at the end. A malformed record returns an error
// wrapping ErrSkip; the caller may count it and call Next again.
func (rd *Reader) Next() (*Record, error) {
	for {
		raw, err := rd.br.ReadBytes(recordTerminator)
		start := rd.Pos
		rd.Pos += int64(len(raw))
		if len(raw) == 0 && err != nil {
			return nil, err
		}
		raw = bytes.TrimRight(raw, "\x1d")
		// Skip stray newlines or padding between records.
		trimmed := bytes.TrimSpace(raw)
		if len(trimmed) == 0 {
			if err != nil {
				return nil, err
			}
			continue
		}
		rec, perr := Parse(trimmed)
		if perr != nil {
			return nil, fmt.Errorf("%w at byte %d: %v", ErrSkip, start, perr)
		}
		return rec, nil
	}
}

// Parse decodes one record without its record terminator.
func Parse(raw []byte) (*Record, error) {
	if len(raw) < 25 {
		return nil, fmt.Errorf("record too short (%d bytes)", len(raw))
	}
	leader := raw[:24]
	base, err := strconv.Atoi(string(leader[12:17]))
	if err != nil {
		return nil, fmt.Errorf("bad base address %q", leader[12:17])
	}
	lenLen, err1 := strconv.Atoi(string(leader[20:21]))
	startLen, err2 := strconv.Atoi(string(leader[21:22]))
	if err1 != nil || err2 != nil || lenLen == 0 || startLen == 0 {
		lenLen, startLen = 4, 5 // UNIMARC default
	}
	entry := 3 + lenLen + startLen
	if base <= 24 || base > len(raw) {
		return nil, fmt.Errorf("base address %d out of range (len %d)", base, len(raw))
	}
	dir := raw[24 : base-1]
	if raw[base-1] != fieldTerminator {
		return nil, errors.New("directory not terminated")
	}
	if len(dir)%entry != 0 {
		return nil, fmt.Errorf("directory length %d not a multiple of %d", len(dir), entry)
	}
	rec := &Record{Leader: string(leader), Fields: make([]Field, 0, len(dir)/entry)}
	for i := 0; i < len(dir); i += entry {
		tag := string(dir[i : i+3])
		ln, e1 := strconv.Atoi(string(dir[i+3 : i+3+lenLen]))
		st, e2 := strconv.Atoi(string(dir[i+3+lenLen : i+entry]))
		if e1 != nil || e2 != nil {
			return nil, fmt.Errorf("bad directory entry %q", dir[i:i+entry])
		}
		from, to := base+st, base+st+ln
		if ln == 0 || to > len(raw) {
			return nil, fmt.Errorf("field %s out of range", tag)
		}
		data := bytes.TrimRight(raw[from:to], "\x1e")
		f := Field{Tag: tag}
		if tag < "010" {
			f.Data = string(data)
		} else {
			if len(data) < 2 {
				return nil, fmt.Errorf("field %s too short", tag)
			}
			f.Ind1, f.Ind2 = data[0], data[1]
			parts := bytes.Split(data[2:], []byte{subfieldDelim})
			for _, p := range parts[1:] { // parts[0] is empty before the first delimiter
				if len(p) == 0 {
					continue
				}
				f.Subfields = append(f.Subfields, Subfield{Code: p[0], Value: string(p[1:])})
			}
		}
		rec.Fields = append(rec.Fields, f)
	}
	return rec, nil
}
