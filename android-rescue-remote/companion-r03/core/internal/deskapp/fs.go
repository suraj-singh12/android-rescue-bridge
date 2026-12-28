package deskapp

import "io/fs"

func subFS() (fs.FS, error) { return fs.Sub(web, "web") }
