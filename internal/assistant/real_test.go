//go:build !windows

package assistant

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"seoaio/desktop/internal/store/storetest"
)

// The tools of this computer, for real: SEOAIO_REAL_TOOL=claude go test -run Real -v. It uses
// the plan of whoever is signed in, so it never runs by itself.
func TestRealTool(t *testing.T) {
	id := os.Getenv("SEOAIO_REAL_TOOL")
	if id == "" {
		t.Skip("SEOAIO_REAL_TOOL is not set")
	}
	db, dir := storetest.Open(t)
	home, err := os.UserHomeDir()
	require.NoError(t, err)
	s := &Service{DB: db, Dir: dir + "/Writer", Home: home}
	if profile := os.Getenv("SEOAIO_REAL_PROFILE"); profile != "" {
		_, err = s.ChooseProfile(t.Context(), id, profile)
		require.NoError(t, err)
	}
	list, err := s.List(t.Context())
	require.NoError(t, err)
	for _, tool := range list.Tools {
		t.Log(tool.ID, tool.State, tool.Plan, "email:", tool.Account != "", "accounts:", len(tool.Profiles))
	}
	site := Site{Name: "Đồi Gió", URL: "https://doigio.example", Short: "Cà phê rang mộc từ Cầu Đất"}
	v60 := Post{Title: "Pha V60", Link: "https://doigio.example/v60", Body: "Pha V60 rất đơn giản và ai cũng có thể làm được ở nhà.\n\n## Tỉ lệ\n\nDùng 15g cà phê va 250g nước. nước 92 độ.  \nRót 3 lần.\n\n## Dụng cụ\n\n- Phễu\n- Giấy lọc"}
	chats := map[string]Chat{
		"article":  {Message: "Viết bài: Pha cà phê V60 tại nhà cho người mới", House: "Xưng “mình”, gọi “bạn”. Không dùng từ “hoàn hảo”."},
		"small":    {Post: v60, Message: "Sửa lỗi chính tả và làm câu mở bài hấp dẫn hơn"},
		"selected": {Post: v60, Selected: "Phễu\nGiấy lọc", Message: "Thêm 3 món nữa vào đây", Earlier: []Turn{{Mine: true, Text: "Viết bài V60"}, {Text: "Đã viết xong."}}},
		"question": {Post: v60, Message: "Bài này còn thiếu gì?"},
	}
	// SEOAIO_REAL_TASK=small sends only that one.
	if only := os.Getenv("SEOAIO_REAL_TASK"); only != "" {
		chats = map[string]Chat{only: chats[only]}
	}
	for name, c := range chats {
		c.Site = site
		begun, first, shown := time.Now(), time.Duration(0), 0
		a, err := s.Chat(t.Context(), id, c, func(Writing) {
			if shown++; shown == 1 {
				first = time.Since(begun)
			}
		})
		require.NoError(t, err, name)
		t.Logf("%s in %s, first words after %s, shown %d times, %d words, missed %d\nREPLY %s\nTITLE %s\nTAGS %v\nCHANGES %q\nBODY %s\n", name, time.Since(begun).Round(time.Second),
			first.Round(100*time.Millisecond), shown, len(strings.Fields(a.Body)), a.Missed, a.Reply, a.Title, a.Tags, a.Changes, a.Body)
	}
	if os.Getenv("SEOAIO_REAL_TASK") == "" {
		text, err := s.Write(t.Context(), id, Task{Site: site, Post: Post{Link: site.URL}, Place: Place{Name: "Danh bạ Ví Dụ", URL: "https://dir.example", Kind: "directory", Format: "html", Language: "vi", Rules: "Không dùng lời quảng cáo", Length: 400, MaxLength: 600}})
		require.NoError(t, err)
		t.Logf("place\nTITLE %s\nTAGS %v\n%s\n", text.Title, text.Tags, text.Body)
	}
}
