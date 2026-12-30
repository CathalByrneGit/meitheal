// Package packages embeds the package definitions that ship with meitheal.
package packages

import (
	"embed"
	"io/fs"

	"github.com/CathalByrneGit/meitheal/pack"
)

//go:embed all:planning-returns
var embedded embed.FS

// Planning is the planning-applications return package.
func Planning() (*pack.Package, error) {
	sub, err := fs.Sub(embedded, "planning-returns")
	if err != nil {
		return nil, err
	}
	return pack.Load(sub)
}
