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

// static.LocalFile checks "/../x" outside its root while http.FileServer
// resolves it inside, so differing 404s revealed which files exist on the host.
type rootedFileSystem struct {
	static.ServeFileSystem
}

func (r rootedFileSystem) Exists(prefix string, filepath string) bool {
	return r.ServeFileSystem.Exists(prefix, path.Clean("/"+filepath))
}
