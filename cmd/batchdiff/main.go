// batchdiff compara la salida de un proceso batch antes y después de un cambio.
//
// Códigos de salida: 0 iguales, 1 con diferencias, 2 error. Sirve para usarlo en un script o en CI.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"batch-regression/internal/diff"
	"batch-regression/internal/layout"
	"batch-regression/internal/record"
)

const usage = `batchdiff - compara la salida de un batch antes y después de un cambio

Uso:
  batchdiff [opciones] ANTES DESPUES

Opciones:
  -layout archivo   diseño de registro: JSON de recordlayout (-f json -expand) o CSV
                    (campo,desde,longitud,tipo[,decimales[,signo]])
  -record nombre    registro a usar del JSON de recordlayout (por defecto: el primero)
  -ebcdic cp037     los archivos están en EBCDIC (bajados en binario) con esa code page
                    (cp037, cp1047, cp1140)
  -lrecl N          largo de registro para archivos binarios. Con -ebcdic y -layout, por
                    defecto es el largo del diseño. Sin -lrecl se lee por línea.
  -key C1,C2        campos clave: compara por clave aunque cambie el orden de los registros
  -ignore C1,C2     campos que no se comparan (fecha de proceso, hora, nro. de corrida...)
  -max N            máximo de registros con detalle (por defecto 50, 0 = todos)
  -f texto|json     formato de salida (por defecto: texto)
  -o archivo        archivo de salida (por defecto: stdout)

Códigos de salida: 0 iguales, 1 con diferencias, 2 error.

Ejemplos:
  batchdiff antes/CTAS.TXT despues/CTAS.TXT
  batchdiff -layout cliente.json -key CLI-NUMERO -ignore CLI-FECHA-PROC antes.txt despues.txt
  batchdiff -ebcdic cp037 -layout cliente.json -key CLI-NUMERO -f json ANTES.BIN DESPUES.BIN
`

func main() {
	code, err := run(os.Args[1:], os.Stdout)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
	}
	os.Exit(code)
}

func run(args []string, stdout io.Writer) (int, error) {
	fs := flag.NewFlagSet("batchdiff", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var (
		layoutPath = fs.String("layout", "", "")
		recordName = fs.String("record", "", "")
		codepage   = fs.String("ebcdic", "", "")
		lrecl      = fs.Int("lrecl", 0, "")
		key        = fs.String("key", "", "")
		ignore     = fs.String("ignore", "", "")
		max        = fs.Int("max", 50, "")
		format     = fs.String("f", "texto", "")
		out        = fs.String("o", "", "")
	)
	if err := fs.Parse(flagsFirst(args)); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprint(stdout, usage)
			return 0, nil
		}
		return 2, fmt.Errorf("%w\n\n%s", err, usage)
	}
	if fs.NArg() != 2 {
		return 2, fmt.Errorf("faltan los dos archivos a comparar\n\n%s", usage)
	}
	if *format != "texto" && *format != "json" {
		return 2, fmt.Errorf("formato %q: usar texto o json", *format)
	}

	opt := diff.Options{Key: split(*key), Ignore: split(*ignore), Max: *max,
		Decoder: record.Decoder{CodePage: *codepage}}
	if *layoutPath != "" {
		l, err := layout.Load(*layoutPath, *recordName)
		if err != nil {
			return 2, fmt.Errorf("diseño %s: %w", *layoutPath, err)
		}
		opt.Layout = l
	}
	if *codepage != "" && *lrecl == 0 {
		if opt.Layout == nil || opt.Layout.Length == 0 {
			return 2, errors.New("con -ebcdic hace falta -lrecl (o un -layout con el largo del registro)")
		}
		*lrecl = opt.Layout.Length
	}

	fa, err := os.Open(fs.Arg(0))
	if err != nil {
		return 2, err
	}
	defer fa.Close()
	fb, err := os.Open(fs.Arg(1))
	if err != nil {
		return 2, err
	}
	defer fb.Close()

	res, err := diff.Compare(record.NewReader(fa, *lrecl), record.NewReader(fb, *lrecl), fs.Arg(0), fs.Arg(1), opt)
	if err != nil {
		return 2, err
	}

	w := stdout
	if *out != "" {
		f, err := os.Create(*out)
		if err != nil {
			return 2, err
		}
		defer f.Close()
		w = f
	}
	if *format == "json" {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		err = enc.Encode(res)
	} else {
		err = writeText(w, res)
	}
	if err != nil {
		return 2, err
	}
	if res.Same() {
		return 0, nil
	}
	return 1, nil
}

func split(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func writeText(w io.Writer, r *diff.Result) error {
	p := func(format string, a ...any) { fmt.Fprintf(w, format, a...) }
	p("ANTES:   %s (%s registros)\n", filepath.Base(r.Before.File), miles(r.Before.Records))
	p("DESPUÉS: %s (%s registros)\n", filepath.Base(r.After.File), miles(r.After.Records))
	mode := "posicional (registro N contra registro N)"
	if r.Mode == "clave" {
		mode = "por clave " + strings.Join(r.Key, " + ")
	}
	p("Modo:    %s\n", mode)
	if r.Layout != "" {
		p("Diseño:  %s\n", r.Layout)
	}
	if len(r.Ignored) > 0 {
		p("Ignora:  %s\n", strings.Join(r.Ignored, ", "))
	}
	p("\n")
	if r.Same() {
		p("RESULTADO: IGUALES ✔  (%s registros comparados)\n", miles(r.Equal))
		return nil
	}
	p("RESULTADO: CON DIFERENCIAS ✘\n")
	p("  iguales %s · modificados %s · solo en ANTES %s · solo en DESPUÉS %s\n",
		miles(r.Equal), miles(r.Changed), miles(r.OnlyBefore), miles(r.OnlyAfter))
	if r.DuplicateKeys > 0 {
		p("  ⚠ %s claves duplicadas: se emparejan en orden de aparición\n", miles(r.DuplicateKeys))
	}
	if len(r.FieldCounts) > 0 {
		p("\nCampos que cambiaron (en cuántos registros):\n")
		width := 0
		for _, fc := range r.FieldCounts {
			width = max(width, len(fc.Field))
		}
		for _, fc := range r.FieldCounts {
			p("  %-*s %s\n", width, fc.Field, miles(fc.Count))
		}
	}
	p("\nDetalle:\n")
	for _, d := range r.Details {
		where := ""
		if d.Key != "" {
			where = "clave " + d.Key + " · "
		}
		switch d.Kind {
		case "modificado":
			p("  ~ %sregistro %d → %d\n", where, d.RecBefore, d.RecAfter)
			for _, f := range d.Fields {
				if f.Column > 0 {
					p("      columna %d\n      - %s\n      + %s\n", f.Column, f.Before, f.After)
				} else {
					p("      %s: %s → %s\n", f.Field, show(f.Before), show(f.After))
				}
			}
		case "solo_antes":
			p("  - %sregistro %d solo en ANTES: %s\n", where, d.RecBefore, d.Record)
		case "solo_despues":
			p("  + %sregistro %d solo en DESPUÉS: %s\n", where, d.RecAfter, d.Record)
		}
	}
	if r.Truncated {
		p("  … hay más diferencias (usá -max 0 para verlas todas, o -f json)\n")
	}
	return nil
}

func show(s string) string {
	if s == "" {
		return "(vacío)"
	}
	return s
}

// miles formatea 12345 como 12.345.
func miles(n int) string {
	s := strconv.Itoa(n)
	if len(s) <= 3 {
		return s
	}
	var b strings.Builder
	pre := len(s) % 3
	if pre > 0 {
		b.WriteString(s[:pre])
	}
	for i := pre; i < len(s); i += 3 {
		if b.Len() > 0 {
			b.WriteByte('.')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}

// flagsFirst permite poner las opciones antes o después de los archivos
// (el paquete flag deja de leer opciones en el primer argumento suelto).
// Todas las opciones de batchdiff llevan valor, salvo -h/-help.
func flagsFirst(args []string) []string {
	var flags, rest []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			rest = append(rest, args[i+1:]...)
			break
		}
		if len(a) > 1 && a[0] == '-' {
			flags = append(flags, a)
			name := strings.TrimLeft(a, "-")
			if !strings.Contains(a, "=") && name != "h" && name != "help" && i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
			continue
		}
		rest = append(rest, a)
	}
	return append(flags, rest...)
}
