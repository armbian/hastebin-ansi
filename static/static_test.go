package static

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestThemePath(t *testing.T) {
	require.Equal(t, "themes/solarized.css", ThemePath(""))
	require.Equal(t, "themes/solarized.css", ThemePath("solarized"))
	require.Equal(t, "themes/classic.css", ThemePath("classic"))
	require.Empty(t, ThemePath("nope"))
	require.Empty(t, ThemePath("../index"))
	require.Empty(t, ThemePath("x/../classic"))
}
