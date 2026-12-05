# AGENTS.md

Guía breve para agentes que usan tagman en un proyecto o trabajan en este repo.

## Usar tagman

- Los campos se validan con tags `validate:"..."` (sintaxis de go-playground/validator,
  subconjunto en el README). Las reglas entre campos van en `func (T) validate() error`;
  no escribas `Validate` a mano en un struct con tags (TM301).
- Una regla nueva es una función `//tagman:rule nombre` cuyo primer parámetro es el valor
  y los demás, los argumentos del tag; devuelve `error`.
- Tras cambiar tags o reglas: `go generate ./...` (o `go run github.com/gucodero/tagman/cmd/tagman ./...`).
  En CI: `go run github.com/gucodero/tagman/cmd/tagman -check ./...`.
- Cada error trae un código `TMxxx`; `go run github.com/gucodero/tagman/cmd/tagman -explain TMxxx`
  lo explica. La tabla está en el README.
- No edites `tagman_gen.go`: se regenera.

## Trabajar en este repo

- `go test ./...`. Tras un cambio intencional en la salida: `go test ./gen -update`
  y revisa el diff de los `.golden`; luego `go generate ./examples/...`.
- Flujo: `internal/analysis` (carga, reglas, tags) → `internal/codegen` → `gen` (la API pública) → `cmd/tagman`.
- Un código de diagnóstico nunca cambia de significado: agrega uno nuevo en `internal/diag/codes.go`
  y actualiza la tabla del README (un test lo comprueba).
- Comentarios y mensajes en inglés; documentación en español.
- La API pública es el runtime (`tagman`, `rules`) y `gen`; un cambio incompatible en ellas se anota
  en «Cambios incompatibles» del README.
