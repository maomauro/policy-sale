// Package migrations incluye los archivos SQL numerados que el orquestador
// aplica al arrancar (ver docs/datos/modelo-de-datos.md).
package migrations

import "embed"

// FS contiene los archivos NNNN_descripcion.sql.
//
//go:embed *.sql
var FS embed.FS
