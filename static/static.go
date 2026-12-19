package static

import (
	"embed"
	"io/fs"
	"strings"
)

//go:embed *.html *.css *.js *.ico *.png *.txt themes/*.css
var StaticFS embed.FS

// DefaultTheme is used when no theme is configured.
const DefaultTheme = "solarized"

// ThemePath returns the embedded stylesheet of a theme, or "" if there is none.
func ThemePath(name string) string {
	if name == "" {
		name = DefaultTheme
	}
	p := "themes/" + name + ".css"
	if !fs.ValidPath(p) || strings.Contains(name, "/") {
		return ""
	}
	if _, err := fs.Stat(StaticFS, p); err != nil {
		return ""
	}
	return p
}
