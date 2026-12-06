<h1 align="center"><img src="doc/gopher-logo.svg" alt="tagman" width="200"></h1>

Validación de structs en Go por **tags** y **generación de código**: sin
reflection en runtime, y con reglas propias que se escriben como funciones.

> **Estado: v0.3, antes de 1.0: la API puede cambiar entre versiones menores**
> (ver [Cambios incompatibles](#cambios-incompatibles)). Forma parte de la familia de
> [newman](https://github.com/gucodero/newman) (inyección de dependencias) y
> [netman](https://github.com/gucodero/netman) (framework HTTP), pero no depende
> de ninguno.

## Cómo se ve

```go
//go:generate go run github.com/gucodero/tagman/cmd/tagman

type SignUp struct {
	Email    string    `json:"email"    validate:"required,email"`
	Name     string    `json:"name"     validate:"required,min=2,max=80"`
	Age      int       `json:"age"      validate:"gte=18,lte=120"`
	TaxID    string    `json:"tax_id"   validate:"required,cuit"`
	Plan     Plan      `json:"plan"     validate:"oneof=free pro 'pro plus'"`
	Website  *string   `json:"website"  validate:"omitempty,url"`
	Tags     []string  `json:"tags"     validate:"max=5,dive,required,lowercase"`
	Address  Address   `json:"address"`
	Contacts []Contact `json:"contacts" validate:"min=1"`
}

// Reglas entre campos: opcional, se llama después de las de los tags.
func (s SignUp) validate() error { ... }
```

`go generate` escribe un `tagman_gen.go` en cada paquete con un método
`Validate() error` por struct. El código generado llama a cada regla
directamente:

```go
func (v SignUp) Validate() error {
	var errs tagman.Errors
	if err := rules.Required(v.Email); err != nil {
		errs.Add(tagman.Path{tagman.Field("email")}, "required", nil, err)
	} else if err := rules.Email(v.Email); err != nil {
		errs.Add(tagman.Path{tagman.Field("email")}, "email", nil, err)
	}
	...
	if err := v.Address.Validate(); err != nil {
		errs.Nested(tagman.Path{tagman.Field("address")}, err)
	}
	...
	return errs.Err()
}
```

El ejemplo completo, con su test, está en [`examples/signup`](examples/signup).

## Instalación

```sh
go get github.com/gucodero/tagman
```

Y en cada paquete con structs a validar (o una sola vez con `./...`):

```go
//go:generate go run github.com/gucodero/tagman/cmd/tagman
```

## Tags

<img src="doc/gopher.svg" alt="El gopher de tagman: un inspector con lupa y una etiqueta validada" width="150" align="right">

La sintaxis es la de [go-playground/validator](https://github.com/go-playground/validator),
en el subconjunto que tagman implementa:

- Las reglas se separan con comas y se aplican **en orden, hasta la primera
  que falla**: `required,email` no informa "email inválido" de un campo vacío.
- Los argumentos van después de `=`, separados por espacios; las comillas
  simples agrupan uno con espacios: `oneof=free pro 'pro plus'`.
- `omitempty`, al principio, salta las demás reglas si el valor es el vacío
  (`""`, `0`, `false`, `nil`, o un slice o mapa sin elementos).
- `dive` aplica las reglas que siguen a cada elemento de un slice, array o
  mapa: `max=5,dive,required,lowercase` limita la lista y valida cada
  etiqueta. Se puede repetir para slices de slices, y `omitempty` puede ir
  justo después de `dive`.
- `validate:"-"` deja el campo fuera, también de la validación anidada.

Las reglas que no aplican al tipo de un campo, los argumentos que no encajan y
los tags mal escritos son errores **al generar**, con `archivo:línea:columna`,
no en producción.

### Structs anidados

Un campo cuyo tipo tiene `Validate() error` (generado o escrito a mano, también
con receptor puntero) se valida sin tag: directo, a través de un puntero o una
interfaz (si no es `nil`), y en cada elemento de un slice, array o mapa, también
detrás de un puntero (`*[]Item`). Un tipo contenedor con nombre que declara su
propio `Validate` (`type Items []Item`) recibe primero la validación de sus
elementos y después su método, que puede revisarlos en conjunto (duplicados,
totales). Un struct sin tags que contiene otro a validar también recibe su
`Validate`.

Los tipos de otros paquetes del mismo módulo se analizan aunque no se generen
en esa ejecución: `tagman ./api` sabe que `model.User` tendrá `Validate`.

Un campo embebido sin nombre JSON aporta sus campos al struct de afuera, como
en `encoding/json`: sus errores no llevan prefijo.

### Punteros

Una regla se aplica a lo que apunta un puntero, salvo que acepte el puntero
mismo con esos argumentos: `required` en un `*string` exige que no sea `nil`;
`min=2` en el mismo campo mide el texto, y `eq=5` en un `*int` compara el número.
Con el puntero en `nil` esas reglas no se llaman y las siguientes del tag sí.

## Reglas incluidas

Están en [`rules`](rules/rules.go), escritas como cualquier regla propia. Los
tipos con nombre (`type Plan string`) se aceptan igual que su tipo base.

| Regla | Acepta | Qué exige |
|---|---|---|
| `required` | comparables, slices, mapas | que no sea el valor vacío; slices y mapas con elementos |
| `min=n`, `max=n` | números | `n` como mínimo / máximo |
| | strings | `n` caracteres (runas) como mínimo / máximo |
| | slices, mapas | `n` elementos como mínimo / máximo |
| `len=n` | strings, slices, mapas | exactamente `n` caracteres o elementos |
| `gt`, `gte`, `lt`, `lte` `=n` | números | mayor, mayor o igual, menor, menor o igual que `n` |
| `eq=x`, `ne=x` | comparables con literal | igual / distinto de `x` |
| `oneof=a b …` | comparables con literal | uno de los valores |
| `email` | strings | dirección como `ana@example.com`, sin nombre visible |
| `url` | strings | URL absoluta con esquema y host |
| `uuid` | strings | UUID en forma canónica (`8-4-4-4-12` hex) |
| `ip` | strings | IPv4 o IPv6 |
| `alpha`, `alphanum`, `numeric` | strings | solo letras; letras y dígitos; número decimal (`-3.14`) |
| `lowercase`, `uppercase` | strings | sin mayúsculas / sin minúsculas |
| `contains=s`, `startswith=s`, `endswith=s` | strings | contiene, empieza o termina con `s` |

## Reglas propias

Una regla es una función con la directiva `//tagman:rule`. Su primer parámetro
es el valor del campo y los demás, los argumentos del tag (strings, números o
booleanos); devuelve `nil` si el valor pasa:

```go
//tagman:rule cuit
func CUIT(v string) error { ... }

//tagman:rule between
func Between(v, min, max int) error { ... }
```

```go
Age int `validate:"between=18 120"` // Between(v.Age, 18, 120)
```

- Pueden ser **genéricas**: `func Positive[T rules.Number](v T) error`. Cada
  parámetro de tipo tiene que deducirse del primer parámetro (TM101).
- Varias funciones pueden declarar **la misma regla** para tipos distintos;
  tagman elige la única que acepta el tipo del campo (así se escriben `min` y
  `max`). Si son varias, es un error (TM203).
- tagman las busca en todo el módulo principal: un tag puede nombrar una regla
  de un paquete que el struct no importa. El código generado sí lo importa, así
  que la regla tiene que ser exportada (o del mismo paquete), no estar en un
  paquete `main` ni en un `internal` ajeno, y su paquete no puede importar el
  del struct (TM206).
- Los argumentos numéricos son literales finitos; los de `int`, `uint` y
  `uintptr` caben en 32 bits, porque el archivo generado compila en todas las
  plataformas (para más, usa `int64`).
- No pueden llamarse como una regla incluida (TM103).

## Reglas entre campos: `validate()`

Un método `validate() error` en el struct se llama al final de `Validate`,
después de los campos. Para señalar un campo, devuelve un `*tagman.FieldError`
con `tagman.Errorf` o, para varios, un `tagman.Errors`:

```go
func (t Trial) validate() error {
	if !t.End.After(t.Start) {
		return tagman.Errorf("end", "must be after start")
	}
	return nil
}
```

Un struct con tags no puede declarar `Validate` (TM301) ni tener un campo
llamado así (TM304): para lo que los tags no expresan está `validate`. Si el
struct embebe otro con `validate`, ese método se llama desde el `Validate` del
embebido, una sola vez.

## Errores

`Validate` devuelve `nil` o un `tagman.Errors`: un `*tagman.FieldError` por
campo que falló, con:

- `Path`: la ruta del campo según sus nombres JSON (o el nombre en Go si no
  tiene), como segmentos: campo, índice o clave de mapa. `Path.String()` la
  escribe como `contacts[1].phone` o `labels[x]`, y `Path.Pointer()` como JSON
  Pointer (RFC 6901), `/contacts/1/phone`, que sirve también para claves con
  `.`, `/` o `]`;
- `Rule` y `Params`: la regla y sus argumentos tal como están en el tag;
- `Err`: el error de la regla (`must be a valid email address`).

`errors.As` funciona con ambos tipos, y en JSON un `FieldError` es:

```json
{"path": "contacts[1].phone", "pointer": "/contacts/1/phone", "rule": "required", "message": "is required"}
```

Un framework como netman los convierte en una respuesta 422. El código
generado arma las rutas solo cuando un campo falla: no reserva memoria cuando
el valor es válido (salvo lo que reserve cada regla, como `url`).

En `validate()`, `tagman.Errorf` recibe la ruta escrita como `Path.String()`
(`"items[2].sku"`); `tagman.ParsePath` hace lo mismo.

## Línea de comandos

```
tagman [flags] [packages]
```

| Flag | Qué hace |
|---|---|
| `-check` | no escribe nada; termina con estado 1 si un `tagman_gen.go` falta, está desactualizado o sobra (para CI) |
| `-dry-run` | imprime los archivos en vez de escribirlos |
| `-json` | imprime el resultado en JSON por stdout: diagnósticos con código, archivos y su estado |
| `-inspect` | como `-json`, y además describe los métodos generados: las reglas de cada campo |
| `-explain TM201` | muestra qué significa un código de diagnóstico; `-explain all` los lista |
| `-tags a,b` | build tags adicionales, sumados a los de `GOFLAGS` |

Sin paquetes usa el directorio actual. tagman borra los `tagman_gen.go` que ya
no tienen tipos que validar (solo los que generó, por su cabecera), y no toca
los que ya tienen el contenido correcto.

- Mientras analiza ignora los `tagman_gen.go` del módulo, que va a regenerar: uno
  desactualizado no rompe la generación. Los de otros módulos sí cuentan.
- Antes de escribir compila los paquetes con el código nuevo: un error en un
  `tagman_gen.go` es un bug de tagman (TM901), y uno sobre `Validate` en tu
  código, como llamarlo en un tipo que no lo recibe, sale como TM001.

### Como librería: `gen`

[`github.com/gucodero/tagman/gen`](gen/gen.go) corre tagman desde otro
programa, como hace netman para encadenar sus generadores en memoria:

```go
res, err := gen.Run(ctx, gen.Config{Dir: dir, Patterns: []string{"./..."}, Overlay: previos})
if err != nil { ... }    // no se pudo correr: falta go, se canceló ctx
if !res.OK() { ... }     // problemas en el código: res.Diagnostics
siguiente := res.Overlay() // los archivos nuevos, sin escribirlos
err = res.Write()        // o res.Check(), como -check
```

`Config.Overlay` son archivos que todavía no existen en disco (los de un
generador anterior), `NoVerify` deja la compilación de prueba para quien
orquesta, y `res.Program` es lo mismo que imprime `-inspect`. Los
`Diagnostic` tienen la forma JSON de los de newman. `gen.Filename`,
`gen.Header` y `gen.IsGenerated` dicen cuál es el archivo de tagman en un
paquete y si un archivo lo generó tagman.

`Config.Pending` es para cuando tagman corre **antes** que otro generador y el
código ya usa lo que ese va a declarar. netman le pasa la aplicación sin los
archivos de newman, que pueden haber quedado viejos y newman regenera después:
sin `Pending`, un `newmanStart()` en `main` detiene todo con
`undefined: newmanStart` (TM001).

```go
gen.Config{Dir: dir, NoVerify: true, Pending: func(name string) bool {
	return esDeNewman(name) // "newmanStart", "newmanInstance", "users.NewController"
}}
```

- tagman deja de informar solo los errores `undefined: <nombre>` de los
  nombres que la función acepta, al analizar y al verificar; cualquier otro
  error sigue siendo TM001. El nombre llega como lo escribe el compilador:
  solo, o con el nombre que ese archivo le da al paquete cuando es de otro
  (`users.NewController`).
- Quien la usa compila los paquetes cuando ya corrieron todos los generadores:
  tagman no distingue un identificador pendiente de uno mal escrito que la
  función acepte.
- Un campo con tag cuyo tipo usa un identificador pendiente es un error
  (TM004), y también una regla con uno en su firma: tagman no conoce el tipo
  y no puede elegir las funciones de las reglas. Sin tag, ese campo no se
  valida.
- Lo que el compilador deduce de un tipo pendiente sí se informa. Es poco
  común: usar un campo o un método que un struct recibe de un tipo pendiente
  embebido, o un import que solo aparece como argumento de un tipo genérico
  pendiente.

### Límites

- Solo se generan structs no genéricos (TM303) de archivos sin build
  constraints ni sufijo de plataforma (TM305): `tagman_gen.go` compila siempre.
- Los `_test.go` no se analizan.
- La ruta de un campo con `json:"-"` es su nombre en Go.

## Cambios incompatibles

- **v0.2.0:** `FieldError.Path` pasa de `string` a `tagman.Path`: usa
  `fe.Path.String()` donde comparabas o imprimías el texto. El código generado
  por v0.1 no compila con v0.2: corre `go generate` al actualizar.
  `tagman.Index` y `tagman.Key` ahora devuelven segmentos, y `tagman.Join`
  pasa a ser el método `Path.Join`.

## Diagnósticos

Los problemas se informan como los del compilador, con un código estable:

```
signup.go:12:2: tagman: field Age of SignUp: rule email does not accept int (TM202)
	rules.Email accepts ~string
```

<!-- diagnostics:begin -->
| Código | Qué pasa |
|---|---|
| TM001 | El código no compila |
| TM002 | Ningún paquete coincide con los patrones |
| TM003 | No se pudo cargar github.com/gucodero/tagman/rules |
| TM004 | Un tipo que tagman necesita lo declara un generador que corre después |
| TM101 | Una función //tagman:rule tiene una firma inválida |
| TM102 | Directiva //tagman mal escrita o fuera de lugar |
| TM103 | Una regla propia usa el nombre de una regla incluida |
| TM201 | Regla desconocida en un tag |
| TM202 | Ninguna función de la regla acepta el tipo del campo |
| TM203 | Varias funciones de la regla aceptan el tipo del campo |
| TM204 | Los argumentos del tag no encajan con la regla |
| TM205 | Tag validate mal escrito |
| TM206 | El código generado no puede llamar a la regla desde el paquete del struct |
| TM301 | El struct ya declara Validate |
| TM302 | El método validate tiene una firma inválida |
| TM303 | Struct genérico con tags validate |
| TM304 | El struct tiene un campo llamado Validate |
| TM305 | Struct con tags en un archivo con build constraints |
| TM901 | Error interno de tagman |
<!-- diagnostics:end -->

## Decisiones

- **Sintaxis de go-playground/validator**, que la mayoría de desarrolladores y
  agentes ya conocen, en un subconjunto que crece con las reglas.
- **Una sola forma de hacer cada cosa:** tags para los campos, `validate()` para
  las reglas entre campos y `//tagman:rule` para extender. Las reglas incluidas
  usan el mismo mecanismo que las propias.
- **Errores al generar, no en runtime:** una regla que no existe o no aplica al
  tipo del campo no compila la validación.
- **Sin reflection:** el código generado es Go plano que se puede leer,
  depurar y medir.

## Desarrollo

```sh
go test ./...
go test ./gen -update   # reescribe los .golden tras un cambio intencional
go generate ./examples/...
```

## Licencia

MIT
