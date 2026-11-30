package frontend

import (
	"embed"
	"io/fs"
	"log"
	"net/http"
)

// BuildFs Embed the build directory from the frontend.
//
//go:embed build/*
//go:embed build/_app/*
var BuildFs embed.FS

// BuildHTTPFS Get the subtree of the embedded files with `build` directory as a root.
func BuildHTTPFS() http.FileSystem {
	build, err := fs.Sub(BuildFs, "build")
	if err != nil {
		log.Fatal(err)
	}
	return http.FS(build)
}
