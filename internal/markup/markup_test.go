package markup_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"seoaio/desktop/internal/markup"
)

func TestMarkdownBecomesWhatThePlaceTakes(t *testing.T) {
	text := "# Tiêu đề\n\nĐoạn **một** với [trang chủ](https://example.org/a).\n\n- mục một\n- mục hai\n\nXem https://example.org/b"

	h, err := markup.To(markup.HTMLText, text)
	require.NoError(t, err)
	require.Contains(t, h, "<h1>Tiêu đề</h1>")
	require.Contains(t, h, `<a href="https://example.org/a">trang chủ</a>`)

	plain, err := markup.To(markup.Plain, text)
	require.NoError(t, err)
	require.Equal(t, "Tiêu đề\n\nĐoạn một với trang chủ (https://example.org/a).\n\n- mục một\n- mục hai\n\nXem https://example.org/b", plain)

	same, err := markup.To(markup.Markdown, "  "+text+"\n")
	require.NoError(t, err)
	require.Equal(t, text, same)
}

func TestCountIsWhatAReaderSees(t *testing.T) {
	require.Equal(t, 8, markup.Count(markup.HTMLText, "<p>Xin <b>chào</b></p><script>alert(1)</script>"))
	require.Equal(t, 9, markup.Count(markup.Markdown, "**chào** "))
	require.Equal(t, 4, markup.Count(markup.Plain, "chào"))
	// A link whose words are its address is not counted twice.
	require.Equal(t, "https://a.example", markup.Text(`<a href="https://a.example">https://a.example</a>`))
	require.Equal(t, "ảnh", markup.Text(`<img src="x.png" alt="ảnh">`))
}
