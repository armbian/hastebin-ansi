package unsafeconv

import (
	"testing"
	"unsafe"

	"github.com/stretchr/testify/require"
)

func TestViews(t *testing.T) {
	for _, tc := range []struct{ name, text string }{{"empty", ""}, {"ascii", "paste content"}, {"unicode", "merhaba 🌍"}, {"binary", "a\x00b\xff"}} {
		t.Run(tc.name, func(t *testing.T) {
			bytes := []byte(tc.text)
			require.Equal(t, tc.text, UnsafeString(bytes))
			require.Equal(t, tc.text, string(UnsafeBytes(tc.text)))
			if len(bytes) > 0 {
				require.Equal(t, unsafe.SliceData(bytes), unsafe.StringData(UnsafeString(bytes)))
				require.Equal(t, unsafe.StringData(tc.text), unsafe.SliceData(UnsafeBytes(tc.text)))
			}
		})
	}
	require.Equal(t, "", UnsafeString(nil))
}

func TestGenericViews(t *testing.T) {
	type text string
	type data []byte
	input := []byte("content")
	require.Equal(t, "content", string(Bytes(text("content"))))
	require.Equal(t, unsafe.SliceData(input), unsafe.SliceData(Bytes(data(input))))
	require.Equal(t, text("content"), Seq[text](input))
	require.Equal(t, data(input), Seq[data](input))
	require.Equal(t, unsafe.SliceData(input), unsafe.SliceData(Seq[data](input)))
	require.Empty(t, Bytes(text("")))
	require.Empty(t, Bytes(data(nil)))
	require.Empty(t, Seq[text](nil))
	require.Nil(t, Seq[data](nil))
}
