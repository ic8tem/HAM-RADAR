package main

import (
	"bytes"
	"encoding/xml"
	"io"
)

func xmlUnmarshal(b []byte, v any) error {
	d := xml.NewDecoder(bytes.NewReader(b))
	d.Strict = false
	d.CharsetReader = func(charset string, in io.Reader) (io.Reader, error) {
		return in, nil
	}
	return d.Decode(v)
}
