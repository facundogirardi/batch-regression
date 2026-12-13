// Package record lee los registros de un archivo batch y decodifica sus campos.
package record

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"

	"batch-regression/internal/ebcdic"
	"batch-regression/internal/layout"
	"batch-regression/internal/numeric"
)

// Reader devuelve un registro por vez.
type Reader struct {
	br    *bufio.Reader
	lrecl int
	n     int
}

// NewReader: con lrecl > 0 lee registros de largo fijo (archivo binario bajado tal cual);
// con lrecl == 0 lee por línea (archivo de texto, \n o \r\n).
func NewReader(r io.Reader, lrecl int) *Reader {
	return &Reader{br: bufio.NewReaderSize(r, 1<<20), lrecl: lrecl}
}

// Next devuelve el próximo registro, o io.EOF al terminar. El slice es propio (se puede guardar).
func (r *Reader) Next() ([]byte, error) {
	if r.lrecl > 0 {
		buf := make([]byte, r.lrecl)
		n, err := io.ReadFull(r.br, buf)
		if err == io.EOF {
			return nil, io.EOF
		}
		if errors.Is(err, io.ErrUnexpectedEOF) {
			return nil, fmt.Errorf("el último registro (%d) tiene %d bytes y LRECL es %d: ¿el archivo se bajó en modo texto o el LRECL es otro?", r.n+1, n, r.lrecl)
		}
		if err != nil {
			return nil, err
		}
		r.n++
		return buf, nil
	}
	line, err := r.br.ReadBytes('\n')
	if len(line) == 0 && err == io.EOF {
		return nil, io.EOF
	}
	if err != nil && err != io.EOF {
		return nil, err
	}
	line = bytes.TrimSuffix(line, []byte("\n"))
	line = bytes.TrimSuffix(line, []byte("\r"))
	r.n++
	return line, nil
}

// Count devuelve cuántos registros se leyeron.
func (r *Reader) Count() int { return r.n }

// Decoder pasa los bytes de un campo a un valor comparable y legible.
type Decoder struct {
	// CodePage vacía: el archivo es texto (ASCII/UTF-8). Si no, es EBCDIC con esa code page.
	CodePage string
}

func (d Decoder) ebcdic() bool { return d.CodePage != "" }

// Slice devuelve los bytes del campo. Si el registro es más corto (líneas de texto recortadas),
// completa con espacios.
func (d Decoder) Slice(rec []byte, f layout.Field) []byte {
	from, to := f.Start-1, f.Start-1+f.Length
	out := make([]byte, f.Length)
	pad := byte(' ')
	if d.ebcdic() {
		pad = 0x40
	}
	for i := range out {
		out[i] = pad
	}
	if from < len(rec) {
		copy(out, rec[from:min(to, len(rec))])
	}
	return out
}

// Value decodifica el campo. Si los bytes no son válidos para el tipo (un COMP-3 con basura,
// por ejemplo) devuelve el hexadecimal marcado con "x'..'", para que la diferencia se vea igual.
func (d Decoder) Value(rec []byte, f layout.Field) string {
	b := d.Slice(rec, f)
	var (
		v   string
		err error
	)
	switch f.Type {
	case "numerico":
		v, err = numeric.DecodeZoned(b, f.Decimals, d.ebcdic())
	case "empaquetado", "fecha", "hora":
		if !d.ebcdic() {
			return d.text(b) // en un archivo de texto ya viene desempaquetado
		}
		v, err = numeric.DecodePacked(b, f.Decimals)
	case "binario", "entero":
		if !d.ebcdic() {
			return d.text(b)
		}
		v, err = numeric.DecodeBinary(b, f.Signed || f.Type == "entero", f.Decimals)
	case "flotante", "logico", "control":
		return raw(b)
	default: // alfanumerico, editado, nacional, desconocido...
		return d.text(b)
	}
	if err != nil {
		return raw(b)
	}
	return v
}

func (d Decoder) text(b []byte) string {
	if !d.ebcdic() {
		return strings.TrimRight(string(b), " ")
	}
	s, err := ebcdic.Decode(b, d.CodePage)
	if err != nil {
		return raw(b)
	}
	return strings.TrimRight(s, " ")
}

func raw(b []byte) string { return "x'" + strings.ToUpper(hex.EncodeToString(b)) + "'" }
