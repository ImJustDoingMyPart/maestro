// Package web embebe las plantillas (el shell y el login) y los archivos estáticos en el binario.
//
// La interfaz es una aplicación de Svelte (src/app/, más los módulos de
// src/ que usa: el visor de logs, el editor de Compose, los gráficos). La
// arma Vite (vite.config.ts) con los paquetes de package-lock.json, y sale
// a static/gen/app/: main.js, nuevo.js, nuevo.css, uPlot.css y los chunks que se cargan aparte.
// La salida se commitea, así un go build alcanza y Node solo hace falta
// para go generate; después de tocar src/ o package.json hay que correr
// go generate ./web.
package web

//go:generate npm ci
//go:generate npm run build

import (
	"embed"
	"io/fs"
)

//go:embed templates static
var files embed.FS

// Templates son las plantillas html/template, con rutas relativas a templates/.
var Templates = mustSub("templates")

// Static son los archivos servidos tal cual (CSS, JS, fuentes), con rutas
// relativas a static/.
var Static = mustSub("static")

func mustSub(dir string) fs.FS {
	sub, err := fs.Sub(files, dir)
	if err != nil {
		panic(err) // solo falla si dir no es una ruta válida: error de programación
	}
	return sub
}
