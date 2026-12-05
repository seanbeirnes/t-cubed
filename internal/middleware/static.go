package middleware

import (
	"path"

	"github.com/gin-contrib/static"
	"github.com/gin-gonic/gin"
)

// NewStatic serves the frontend build from ./static.
func NewStatic() gin.HandlerFunc {
	return newStatic("./static")
}

func newStatic(root string) gin.HandlerFunc {
	return static.Serve("/", rootedFileSystem{static.LocalFile(root, false)})
}

// rootedFileSystem anchors request paths at the root before checking that a
// file exists. static.LocalFile joins "/../x" onto its root as-is and so checks
// files outside it, while http.FileServer resolves the same path inside the
// root. The mismatch let different 404s reveal which files exist on the host.
type rootedFileSystem struct {
	static.ServeFileSystem
}

func (r rootedFileSystem) Exists(prefix string, filepath string) bool {
	return r.ServeFileSystem.Exists(prefix, path.Clean("/"+filepath))
}
