// Package layout carga el diseño de registro que se usa para comparar campo por campo.
//
// Acepta dos formatos:
//   - el JSON que genera recordlayout (`recordlayout -f json -expand ...`), y
//   - un CSV simple: campo,desde,longitud,tipo[,decimales[,signo]].
package layout

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

// Field es un campo elemental del registro. Start es 1-based, como en el diseño.
type Field struct {
	Name     string `json:"campo"`
	Path     string `json:"ruta,omitempty"`
	Type     string `json:"tipo"`
	Start    int    `json:"desde"`
	Length   int    `json:"longitud"`
	Decimals int    `json:"decimales,omitempty"`
	Signed   bool   `json:"con_signo,omitempty"`
}

// Layout es el diseño de un registro.
type Layout struct {
	Name   string
	Length int
	Fields []Field
}

// Matches dice si el nombre pedido por el usuario corresponde al campo (por nombre o por ruta).
func (f Field) Matches(name string) bool {
	n := strings.ToUpper(strings.TrimSpace(name))
	return n == strings.ToUpper(f.Name) || (f.Path != "" && n == strings.ToUpper(f.Path))
}

// Find devuelve los campos que coinciden con cada nombre; falla si alguno no existe.
func (l *Layout) Find(names []string) ([]int, error) {
	var idx []int
	for _, n := range names {
		found := false
		for i, f := range l.Fields {
			if f.Matches(n) {
				idx = append(idx, i)
				found = true
			}
		}
		if !found {
			return nil, fmt.Errorf("el campo %q no está en el diseño %s", n, l.Name)
		}
	}
	return idx, nil
}

// Load lee el diseño desde un archivo. record elige el registro del JSON (vacío: el primero).
func Load(path, record string) (*Layout, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	trimmed := strings.TrimSpace(string(data))
	if strings.HasPrefix(trimmed, "{") {
		return parseRecordLayoutJSON(data, record)
	}
	return parseCSV(strings.NewReader(string(data)))
}

// --- JSON de recordlayout ---

type rlDocument struct {
	Records []struct {
		Name   string `json:"registro"`
		Length int    `json:"longitud"`
		Fields []struct {
			Name      string `json:"campo"`
			Path      string `json:"ruta"`
			Type      string `json:"tipo"`
			Start     int    `json:"desde"`
			Length    int    `json:"longitud"`
			Decimals  int    `json:"decimales"`
			Signed    bool   `json:"con_signo"`
			Occurs    int    `json:"ocurrencias"`
			Redefines string `json:"redefine"`
		} `json:"campos"`
	} `json:"registros"`
}

func parseRecordLayoutJSON(data []byte, record string) (*Layout, error) {
	var doc rlDocument
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("JSON de recordlayout inválido: %w", err)
	}
	if len(doc.Records) == 0 {
		return nil, errors.New("el JSON no tiene registros")
	}
	ri := 0
	if record != "" {
		ri = -1
		var names []string
		for i, r := range doc.Records {
			names = append(names, r.Name)
			if strings.EqualFold(r.Name, record) {
				ri = i
			}
		}
		if ri < 0 {
			return nil, fmt.Errorf("no está el registro %q (hay: %s)", record, strings.Join(names, ", "))
		}
	}
	r := doc.Records[ri]
	out := &Layout{Name: r.Name, Length: r.Length}

	// Lo que redefine a otro campo se saltea (con sus hijos): los mismos bytes ya se comparan
	// con el campo original.
	var redefRoots []string
	for _, f := range r.Fields {
		if f.Redefines != "" {
			redefRoots = append(redefRoots, f.Path)
		}
	}
	under := func(path string) bool {
		for _, root := range redefRoots {
			if path == root || strings.HasPrefix(path, root+".") {
				return true
			}
		}
		return false
	}

	for _, f := range r.Fields {
		if f.Type == "grupo" || under(f.Path) {
			continue
		}
		if f.Occurs > 0 {
			return nil, fmt.Errorf("el campo %s tiene OCCURS sin desplegar: generá el JSON con `recordlayout -expand`", f.Name)
		}
		out.Fields = append(out.Fields, Field{
			Name: f.Name, Path: f.Path, Type: f.Type, Start: f.Start, Length: f.Length,
			Decimals: f.Decimals, Signed: f.Signed,
		})
	}
	uniqueNames(out.Fields)
	return out, out.validate()
}

// uniqueNames: con OCCURS desplegados se repiten nombres (CTA-NUMERO en cada ocurrencia).
// En ese caso se muestra la ruta sin el nombre del registro: CLI-CUENTAS(2).CTA-NUMERO.
func uniqueNames(fields []Field) {
	count := map[string]int{}
	for _, f := range fields {
		count[strings.ToUpper(f.Name)]++
	}
	for i, f := range fields {
		if count[strings.ToUpper(f.Name)] > 1 && f.Path != "" {
			if _, rest, ok := strings.Cut(f.Path, "."); ok {
				fields[i].Name = rest
			}
		}
	}
}

// --- CSV simple ---

func parseCSV(r io.Reader) (*Layout, error) {
	cr := csv.NewReader(r)
	cr.Comment = '#'
	cr.FieldsPerRecord = -1
	cr.TrimLeadingSpace = true
	rows, err := cr.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("CSV de diseño inválido: %w", err)
	}
	out := &Layout{Name: "CSV"}
	for i, row := range rows {
		if i == 0 && len(row) > 0 && strings.EqualFold(strings.TrimSpace(row[0]), "campo") {
			continue // encabezado
		}
		if len(row) < 4 {
			return nil, fmt.Errorf("línea %d: se esperan al menos 4 columnas (campo,desde,longitud,tipo)", i+1)
		}
		start, err1 := strconv.Atoi(strings.TrimSpace(row[1]))
		length, err2 := strconv.Atoi(strings.TrimSpace(row[2]))
		if err1 != nil || err2 != nil {
			return nil, fmt.Errorf("línea %d: desde y longitud deben ser números", i+1)
		}
		f := Field{Name: strings.TrimSpace(row[0]), Type: normType(row[3]), Start: start, Length: length}
		if len(row) > 4 && strings.TrimSpace(row[4]) != "" {
			if f.Decimals, err = strconv.Atoi(strings.TrimSpace(row[4])); err != nil {
				return nil, fmt.Errorf("línea %d: decimales inválidos", i+1)
			}
		}
		if len(row) > 5 {
			s := strings.ToLower(strings.TrimSpace(row[5]))
			f.Signed = s == "s" || s == "si" || s == "sí" || s == "true" || s == "1"
		}
		if end := f.Start + f.Length - 1; end > out.Length {
			out.Length = end
		}
		out.Fields = append(out.Fields, f)
	}
	return out, out.validate()
}

// normType acepta los nombres de recordlayout y algunos alias habituales.
func normType(t string) string {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "x", "a", "alfa", "alfanumerico", "alfanumérico", "texto":
		return "alfanumerico"
	case "9", "n", "zoned", "numerico", "numérico":
		return "numerico"
	case "p", "comp-3", "empaquetado", "packed":
		return "empaquetado"
	case "b", "comp", "binario", "binary":
		return "binario"
	case "i", "entero":
		return "entero"
	default:
		return strings.ToLower(strings.TrimSpace(t))
	}
}

func (l *Layout) validate() error {
	if len(l.Fields) == 0 {
		return errors.New("el diseño no tiene campos elementales")
	}
	for _, f := range l.Fields {
		if f.Start < 1 || f.Length < 1 {
			return fmt.Errorf("campo %s: desde/longitud inválidos (%d, %d)", f.Name, f.Start, f.Length)
		}
		if l.Length > 0 && f.Start+f.Length-1 > l.Length {
			return fmt.Errorf("campo %s: termina en %d, después del largo del registro (%d)", f.Name, f.Start+f.Length-1, l.Length)
		}
	}
	return nil
}
