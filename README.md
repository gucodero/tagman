# tagman

Validación de structs en Go por **tags** y **generación de código**: sin
reflection en runtime, y con reglas propias que se escriben como funciones.

> **Estado: en diseño.** Este README describe la API acordada; todavía no hay
> código. Forma parte de la familia de [newman](https://github.com/gucodero/newman)
> (inyección de dependencias) y [netman](https://github.com/gucodero/netman)
> (framework HTTP), pero no depende de ninguno.

## Cómo se ve

```go
type CreateUserBody struct {
	Email string `json:"email"  validate:"required,email"`
	Age   int    `json:"age"    validate:"between=18 120"`
	TaxID string `json:"tax_id" validate:"required,cuit"`
}

// Reglas entre campos: opcional, se llama después de las de los tags.
func (b CreateUserBody) validate() error { ... }
```

```sh
go run github.com/gucodero/tagman/cmd/tagman ./...
```

tagman escribe un `tagman_gen.go` en cada paquete con un método
`Validate() error` por struct. El código generado llama a cada regla
directamente, por ejemplo `Between(b.Age, 18, 120)`.

## Reglas propias

Una regla es una función con la directiva `//tagman:rule`. Su primer parámetro
es el valor del campo y los demás, los argumentos del tag:

```go
//tagman:rule cuit
func CUIT(v string) error { ... }

//tagman:rule between
func Between(v, min, max int) error { ... }
```

Al generar, tagman comprueba que la regla existe, que su primer parámetro
acepta el tipo del campo y que los argumentos del tag (`18 120`) encajan con
los demás parámetros. Un error ahí se reporta con `archivo:línea:columna` antes
de compilar, no en producción.

Las reglas incluidas (`required`, `email`, `min`, `max`, `oneof`…) se escriben
igual, en un paquete de funciones: no hay dos mecanismos.

## Decisiones

- **Sintaxis de [go-playground/validator](https://github.com/go-playground/validator)**
  (`required`, `min=1`, `oneof=a b`), que la mayoría de desarrolladores y
  agentes ya conocen, en un subconjunto que crece con las reglas.
- **Una sola forma de hacer cada cosa:** tags para los campos, `validate()` para
  las reglas entre campos y `//tagman:rule` para extender.
- **Errores por campo:** `tagman.Errors`, con la ruta del campo según su nombre
  JSON (`items[2].email`), la regla y sus parámetros. Un framework como netman
  los convierte en una respuesta 422.

## Licencia

MIT
