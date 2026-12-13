# batch-regression

![Go](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white)

**`batchdiff`** compara la salida de un proceso batch **antes y después de un cambio** y dice exactamente qué registros y qué campos cambiaron. Es la "prueba de regresión" que falta cuando se toca un programa Natural o COBOL, o cuando se migra un batch a Go: se corre el proceso viejo y el nuevo con la misma entrada y se comparan las salidas.

```
$ batchdiff -layout testdata/movim.csv -key CUENTA -ignore FECHA-PROC testdata/antes.txt testdata/despues.txt
ANTES:   antes.txt (4 registros)
DESPUÉS: despues.txt (4 registros)
Modo:    por clave CUENTA
Diseño:  CSV
Ignora:  FECHA-PROC

RESULTADO: CON DIFERENCIAS ✘
  iguales 2 · modificados 1 · solo en ANTES 1 · solo en DESPUÉS 1

Campos que cambiaron (en cuántos registros):
  IMPORTE 1

Detalle:
  ~ clave 0000012345 · registro 1 → 2
      IMPORTE: 1500.75 → 1500.76
  + clave 0000012349 · registro 4 solo en DESPUÉS: 0000012349202612020000000730000DPLAZO FIJO
  - clave 0000012348 · registro 4 solo en ANTES: 0000012348202612010000000500000DTRANSFERENCIA
```

## Qué resuelve

- **Compara por campo, no por byte.** Con el diseño de registro, un importe COMP-3 se muestra como `-1520.75 → -1520.76`, no como hexadecimal.
- **Ignora lo que cambia en cada corrida:** fecha de proceso, hora, número de lote (`-ignore`).
- **Compara por clave** (`-key`): si el proceso nuevo ordena distinto, los registros igual se emparejan.
- **Lee archivos de texto o binarios EBCDIC** (bajados del mainframe en binario), con zoned, empaquetado (COMP-3) y binario (COMP).
- **Resume qué campos cambiaron y en cuántos registros**, para ver de un vistazo si es un error puntual o sistemático.
- **Sirve para scripts y CI:** código de salida 0 (iguales), 1 (con diferencias) o 2 (error), y salida en JSON (`-f json`).

## Instalación

Requiere Go 1.27 o superior.

```bash
go install ./cmd/batchdiff        # o: go build -o batchdiff ./cmd/batchdiff
```

## Uso

```
batchdiff [opciones] ANTES DESPUES
```

| Opción | Qué hace |
|---|---|
| `-layout archivo` | Diseño de registro: JSON de [recordlayout](../recordlayout) o CSV simple |
| `-record nombre` | Registro a usar del JSON (por defecto, el primero) |
| `-ebcdic cp037` | Los archivos están en EBCDIC (`cp037`, `cp1047`, `cp1140`) |
| `-lrecl N` | Largo de registro de un archivo binario. Con `-ebcdic` y `-layout` se toma del diseño |
| `-key C1,C2` | Compara por clave (el orden de los registros no importa) |
| `-ignore C1,C2` | Campos que no se comparan |
| `-max N` | Máximo de registros con detalle (por defecto 50; `0` = todos) |
| `-f texto\|json` | Formato de salida |
| `-o archivo` | Archivo de salida |

Las opciones pueden ir antes o después de los archivos. Los campos de `-key` e `-ignore` se pueden nombrar por nombre o por ruta, sin importar mayúsculas.

### El diseño de registro

**Opción 1: desde el fuente, con recordlayout** (recomendada). Sale directo del copybook COBOL o de la data area Natural:

```bash
recordlayout -y -f json -expand -o cliente.json CLIENTE.cpy
batchdiff -ebcdic cp037 -layout cliente.json -key CLI-NUMERO ANTES.BIN DESPUES.BIN
```

Usá `-expand` para que cada OCCURS se compare ocurrencia por ocurrencia. Los campos con REDEFINES se saltean, porque esos bytes ya se comparan con el campo original.

**Opción 2: un CSV a mano** (`campo,desde,longitud,tipo[,decimales[,signo]]`):

```csv
campo,desde,longitud,tipo,decimales,signo
CUENTA,1,10,X
FECHA-PROC,11,8,9
IMPORTE,19,13,9,2,s
```

| Tipo | Alias | En texto | En EBCDIC |
|---|---|---|---|
| `alfanumerico` | `X`, `A` | texto | texto según la code page |
| `numerico` | `9`, `N`, `zoned` | dígitos (con sobrepunzado `{ A-I } J-R`) | zoned, signo en la zona |
| `empaquetado` | `P`, `COMP-3` | se compara como texto | COMP-3 |
| `binario` | `B`, `COMP` | se compara como texto | big-endian de 2, 4 u 8 bytes |
| `entero` | `I` (Natural) | se compara como texto | binario con signo |

Si un campo numérico tiene bytes inválidos (basura en un COMP-3, por ejemplo), se muestra en hexadecimal (`x'00FF'`) y se compara igual.

### Sin diseño

Sin `-layout` se compara cada registro como texto, en orden, y se muestra la primera columna distinta. Sirve para listados y reportes.

## Cómo armar una prueba de regresión

1. Elegí una entrada representativa: un día real de producción **enmascarado**, o un set de prueba.
2. Corré el proceso **actual** y guardá la salida como `antes`.
3. Corré el proceso **cambiado** (o migrado) con la misma entrada y guardá la salida como `despues`.
4. `batchdiff -layout ... -key ... -ignore FECHA-PROC antes despues`
5. Toda diferencia tiene que estar explicada por el cambio. Si no, es un bug.

Con `-f json` y el código de salida se puede automatizar en un pipeline.

## Límites

- En el modo por clave el archivo `ANTES` se carga en memoria. Para archivos de varios GB, compará en modo posicional (que lee en streaming) o partí el archivo.
- No compara registros de largo variable (RECFM=VB) con RDW. Bajalos convertidos a largo fijo o a texto.

## Estructura

```
cmd/batchdiff/       CLI
internal/layout/     carga del diseño (JSON de recordlayout o CSV)
internal/record/     lectura de registros y decodificación de campos
internal/diff/       comparación posicional y por clave
internal/ebcdic/     code pages EBCDIC (de mainframe-data-mcp)
internal/numeric/    zoned, COMP-3 y binario (de mainframe-data-mcp)
testdata/            ejemplos
```
