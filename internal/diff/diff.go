// Package diff compara dos archivos batch registro por registro y, con diseño, campo por campo.
package diff

import (
	"errors"
	"io"
	"sort"
	"strings"

	"batch-regression/internal/layout"
	"batch-regression/internal/record"
)

// Options configura la comparación.
type Options struct {
	Layout  *layout.Layout // nil: se compara el registro entero como texto
	Key     []string       // campos clave: con clave, el orden de los registros no importa
	Ignore  []string       // campos que cambian en cada corrida (fecha de proceso, hora, nro. de lote)
	Decoder record.Decoder
	Max     int // máximo de registros con detalle (0: sin límite)
}

// Side describe uno de los dos archivos.
type Side struct {
	File    string `json:"archivo"`
	Records int    `json:"registros"`
}

// FieldDiff es un campo que cambió.
type FieldDiff struct {
	Field  string `json:"campo"`
	Before string `json:"antes"`
	After  string `json:"despues"`
	Column int    `json:"columna,omitempty"` // sin diseño: primera columna distinta (1-based)
}

// Detail es un registro con diferencias.
type Detail struct {
	Kind      string      `json:"tipo"` // modificado | solo_antes | solo_despues
	Key       string      `json:"clave,omitempty"`
	RecBefore int         `json:"registro_antes,omitempty"`
	RecAfter  int         `json:"registro_despues,omitempty"`
	Fields    []FieldDiff `json:"campos,omitempty"`
	Record    string      `json:"registro,omitempty"` // contenido, para los que están de un solo lado
}

// FieldCount dice en cuántos registros cambió un campo.
type FieldCount struct {
	Field string `json:"campo"`
	Count int    `json:"registros"`
}

// Result es el resultado completo.
type Result struct {
	Before        Side         `json:"antes"`
	After         Side         `json:"despues"`
	Layout        string       `json:"diseno,omitempty"`
	Mode          string       `json:"modo"` // posicional | clave
	Key           []string     `json:"clave,omitempty"`
	Ignored       []string     `json:"ignorados,omitempty"`
	Equal         int          `json:"iguales"`
	Changed       int          `json:"modificados"`
	OnlyBefore    int          `json:"solo_antes"`
	OnlyAfter     int          `json:"solo_despues"`
	DuplicateKeys int          `json:"claves_duplicadas,omitempty"`
	FieldCounts   []FieldCount `json:"campos_con_diferencias,omitempty"`
	Details       []Detail     `json:"detalle"`
	Truncated     bool         `json:"detalle_recortado,omitempty"`
}

// Same dice si los archivos son equivalentes.
func (r *Result) Same() bool { return r.Changed == 0 && r.OnlyBefore == 0 && r.OnlyAfter == 0 }

type comparer struct {
	opt     Options
	keyIdx  []int
	ignored map[int]bool
	res     *Result
	counts  map[string]int
}

// Compare compara before con after.
func Compare(before, after *record.Reader, beforeName, afterName string, opt Options) (*Result, error) {
	c := &comparer{opt: opt, ignored: map[int]bool{}, counts: map[string]int{},
		res: &Result{Mode: "posicional", Details: []Detail{}}}
	c.res.Before.File, c.res.After.File = beforeName, afterName
	if opt.Layout != nil {
		c.res.Layout = opt.Layout.Name
		ig, err := opt.Layout.Find(opt.Ignore)
		if err != nil {
			return nil, err
		}
		for _, i := range ig {
			c.ignored[i] = true
			c.res.Ignored = append(c.res.Ignored, opt.Layout.Fields[i].Name)
		}
		if len(opt.Key) > 0 {
			if c.keyIdx, err = opt.Layout.Find(opt.Key); err != nil {
				return nil, err
			}
			c.res.Mode = "clave"
			for _, i := range c.keyIdx {
				c.res.Key = append(c.res.Key, opt.Layout.Fields[i].Name)
			}
		}
	} else if len(opt.Key) > 0 || len(opt.Ignore) > 0 {
		return nil, errors.New("para usar -key o -ignore hace falta el diseño de registro (-layout)")
	}

	var err error
	if c.res.Mode == "clave" {
		err = c.byKey(before, after)
	} else {
		err = c.positional(before, after)
	}
	if err != nil {
		return nil, err
	}
	c.res.Before.Records, c.res.After.Records = before.Count(), after.Count()
	for f, n := range c.counts {
		c.res.FieldCounts = append(c.res.FieldCounts, FieldCount{f, n})
	}
	sort.Slice(c.res.FieldCounts, func(i, j int) bool {
		a, b := c.res.FieldCounts[i], c.res.FieldCounts[j]
		return a.Count > b.Count || (a.Count == b.Count && a.Field < b.Field)
	})
	return c.res, nil
}

// positional compara el registro N de un archivo con el registro N del otro, leyendo en streaming.
func (c *comparer) positional(before, after *record.Reader) error {
	for n := 1; ; n++ {
		a, errA := before.Next()
		b, errB := after.Next()
		if errA != nil && !errors.Is(errA, io.EOF) {
			return errA
		}
		if errB != nil && !errors.Is(errB, io.EOF) {
			return errB
		}
		switch {
		case errA == io.EOF && errB == io.EOF:
			return nil
		case errB == io.EOF:
			c.only("solo_antes", "", n, 0, a)
		case errA == io.EOF:
			c.only("solo_despues", "", 0, n, b)
		default:
			c.pair("", n, n, a, b)
		}
	}
}

type entry struct {
	rec []byte
	n   int
}

// byKey carga el archivo "antes" en memoria indexado por clave y recorre "después".
func (c *comparer) byKey(before, after *record.Reader) error {
	index := map[string][]entry{}
	var order []string
	for {
		rec, err := before.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		k := c.key(rec)
		if _, ok := index[k]; !ok {
			order = append(order, k)
		} else {
			c.res.DuplicateKeys++
		}
		index[k] = append(index[k], entry{rec, before.Count()})
	}
	seenAfter := map[string]bool{}
	for {
		rec, err := after.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		k := c.key(rec)
		if seenAfter[k] {
			c.res.DuplicateKeys++
		}
		seenAfter[k] = true
		if list := index[k]; len(list) > 0 {
			c.pair(k, list[0].n, after.Count(), list[0].rec, rec)
			index[k] = list[1:]
			continue
		}
		c.only("solo_despues", k, 0, after.Count(), rec)
	}
	for _, k := range order {
		for _, e := range index[k] {
			c.only("solo_antes", k, e.n, 0, e.rec)
		}
	}
	return nil
}

func (c *comparer) key(rec []byte) string {
	parts := make([]string, len(c.keyIdx))
	for i, fi := range c.keyIdx {
		parts[i] = c.opt.Decoder.Value(rec, c.opt.Layout.Fields[fi])
	}
	return strings.Join(parts, "|")
}

func (c *comparer) pair(key string, na, nb int, a, b []byte) {
	var diffs []FieldDiff
	if c.opt.Layout == nil {
		va, vb := c.wholeText(a), c.wholeText(b)
		if va != vb {
			diffs = append(diffs, FieldDiff{Field: "REGISTRO", Before: va, After: vb, Column: firstDiff(va, vb)})
		}
	} else {
		for i, f := range c.opt.Layout.Fields {
			if c.ignored[i] {
				continue
			}
			va, vb := c.opt.Decoder.Value(a, f), c.opt.Decoder.Value(b, f)
			if va != vb {
				diffs = append(diffs, FieldDiff{Field: f.Name, Before: va, After: vb})
			}
		}
	}
	if len(diffs) == 0 {
		c.res.Equal++
		return
	}
	c.res.Changed++
	for _, d := range diffs {
		c.counts[d.Field]++
	}
	c.add(Detail{Kind: "modificado", Key: key, RecBefore: na, RecAfter: nb, Fields: diffs})
}

func (c *comparer) only(kind, key string, na, nb int, rec []byte) {
	if kind == "solo_antes" {
		c.res.OnlyBefore++
	} else {
		c.res.OnlyAfter++
	}
	c.add(Detail{Kind: kind, Key: key, RecBefore: na, RecAfter: nb, Record: c.wholeText(rec)})
}

func (c *comparer) add(d Detail) {
	if c.opt.Max > 0 && len(c.res.Details) >= c.opt.Max {
		c.res.Truncated = true
		return
	}
	c.res.Details = append(c.res.Details, d)
}

func (c *comparer) wholeText(rec []byte) string {
	f := layout.Field{Name: "REGISTRO", Type: "alfanumerico", Start: 1, Length: max(len(rec), 1)}
	return c.opt.Decoder.Value(rec, f)
}

func firstDiff(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	for i := 0; i < len(ra) && i < len(rb); i++ {
		if ra[i] != rb[i] {
			return i + 1
		}
	}
	return min(len(ra), len(rb)) + 1
}
