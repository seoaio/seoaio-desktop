//go:build !windows

package assistant

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"seoaio/desktop/internal/fault"
)

const v60 = "Mở bài.\n\n## Tỉ lệ\n\nDùng 15g cà phê va  \n250g nước.\n\n- Phễu\n- Giấy"

func TestAnAnswerIsTakenApart(t *testing.T) {
	a, ok := parseChat("Đã sửa **hai** chỗ.\r\n\n@@@ REPLACE\ncà phê va 250g\n@@@ WITH\ncà phê và 250g\n@@@ END\n\n@@@ REPLACE\n- Giấy\n@@@ WITH\n- Giấy\n- Cân\n@@@ END\n@@@ REPLACE\nMở bài.\n@@@ WITH\n@@@ END\n@@@ TITLE: Pha V60\n@@@ TAGS: a, #b\n")
	require.True(t, ok)
	require.Equal(t, "Đã sửa **hai** chỗ.", a.Reply)
	require.Equal(t, "Pha V60", a.Title)
	require.Equal(t, []string{"a", "b"}, a.Tags)
	got, missed := a.placed(v60)
	require.Empty(t, missed)
	require.Equal(t, []Change{{"cà phê va  \n250g", "cà phê và 250g"}, {"- Giấy", "- Giấy\n- Cân"}, {"Mở bài.", ""}}, got.Changes, "with the passage as the text has it")

	a, ok = parseChat("Bài đây.\n@@@ ARTICLE\nTITLE: T\nTAGS: x\n---\nThân\n\n---\n\nhết\n@@@ END\nChúc vui.")
	require.True(t, ok)
	require.Equal(t, Answer{Reply: "Bài đây.\nChúc vui.", Title: "T", Tags: []string{"x"}, Body: "Thân\n\n---\n\nhết", Changes: []Change{}}, a)

	a, ok = parseChat("Bài còn thiếu phần giá.")
	require.True(t, ok)
	require.Empty(t, a.Body+a.Title)
	for _, bad := range []string{"", "@@@ ARTICLE\nkhông có tiêu đề"} {
		_, ok = parseChat(bad)
		require.False(t, ok, bad)
	}
	for _, no := range []string{"không có", "a", "", "  "} { // absent, or more than once
		_, ok = find("a a", no)
		require.False(t, ok, no)
	}
}

func TestAnAnswerShowsWhileItIsWritten(t *testing.T) {
	for text, want := range map[string]Writing{
		"":                           {},
		"Đang s":                     {Reply: "Đang s"},
		"Xong.\n@@":                  {Reply: "Xong."},
		"Xong.\n@@@ REPLACE\ncũ\n@@": {Reply: "Xong."},
		"Bài đây.\n\n@@@ ARTICLE\nTITLE: T\nTA":                        {Reply: "Bài đây."},
		"Bài đây.\n@@@ ARTICLE\nTITLE: T\n---\n## Một\nhai":            {Reply: "Bài đây.", Body: "## Một\nhai"},
		"Bài đây.\n@@@ ARTICLE\nTITLE: T\n---\n## Một\nhai\n@@@ END\n": {Reply: "Bài đây.", Body: "## Một\nhai"},
	} {
		require.Equal(t, want, soFar(text), text)
	}
}

// What was said before goes along, the answer is shown as it comes, and a passage that is not
// in the text is asked for once more.
func TestClaudeCodeTalksAboutAPost(t *testing.T) {
	s, dir := computer(t, map[string]string{"claude": `n=$(ls .. | grep -c stdin); cat > ../stdin$n; printf '%s\n' "$@" > ../args
echo '{"type":"system"}'
echo '{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"thinking_delta","thinking":"hm"}}}'
echo '{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"Đã sửa."}}}'
if [ $n = 0 ]; then old='không có'; else old='15g'; fi
printf '%s\n' '{"type":"result","is_error":false,"result":"Đã sửa.\n@@@ REPLACE\n'"$old"'\n@@@ WITH\n16 g\n@@@ END"}'`})
	shown := []Writing{}
	a, err := s.Chat(t.Context(), "claude", Chat{
		Message: "Sửa bí-mật", Selected: "15g cà phê", Post: Post{Body: v60}, Words: 100,
		Earlier: []Turn{{Mine: true, Text: "Câu trước"}, {Text: "Trả lời trước"}},
	}, func(w Writing) { shown = append(shown, w) })
	require.NoError(t, err)
	require.Equal(t, []Change{{"15g", "16 g"}}, a.Changes)
	require.Zero(t, a.Missed)
	require.Contains(t, shown, Writing{Reply: "Đã sửa."})

	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join(dir, name))
		require.NoError(t, err)
		return string(b)
	}
	first, second := read("stdin0"), read("stdin1")
	for _, want := range []string{"Owner: Câu trước\nYou: Trả lời trước", "has selected this part", "about 500 words", "The owner now says:\nSửa bí-mật"} {
		require.Contains(t, first, want)
	}
	require.True(t, strings.HasPrefix(second, first))
	require.Contains(t, second, "exactly once:\nkhông có\n")
	require.NotContains(t, read("args"), "bí-mật")
	require.Contains(t, read("args"), "You are the writing partner")

	_, err = s.Chat(t.Context(), "claude", Chat{Message: "  "}, nil)
	require.Equal(t, "assistant.nothing_to_write", fault.CodeOf(err))
}

func TestTheShapeAndTheLengthOfANewArticle(t *testing.T) {
	p := Chat{Message: "V60 là gì", House: " Xưng mình, gọi bạn "}.prompt()
	for _, want := range []string{"1,500 to 2,500 words", "frequently asked questions", "Length: that of the shape", "every text for this website:\nXưng mình, gọi bạn\n", "There is no article yet."} {
		require.Contains(t, p, want)
	}
	for words, want := range map[int]string{2500: "about 2500 words", 100: "about 500 words", 90000: "about 5000 words"} {
		require.Contains(t, Chat{Message: "x", Words: words}.prompt(), want)
	}
	long := make([]Turn, 50)
	long[29].Text, long[30].Text = "quá cũ", "còn nhớ"
	p = Chat{Message: "x", Earlier: long}.prompt()
	require.Contains(t, p, "còn nhớ")
	require.NotContains(t, p, "quá cũ")
}
