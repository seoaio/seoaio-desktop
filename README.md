# SEOAIO Desktop

Ứng dụng giúp chủ website đặt link. Ứng dụng chuẩn bị nội dung, mở đúng trang hoặc đăng qua API của nơi nhận, và ghi lại kết quả. Người dùng là người bấm gửi, từng bài một. Ứng dụng làm việc theo không gian làm việc và website của bạn trên [SEOAIO](https://seoaio.org), nên cần đăng nhập trước; bài viết, link và tiến độ vẫn nằm trên máy của bạn.

*English: a desktop app for website owners who place links. It prepares the content, opens the right page or posts through the place's API, and keeps track of the result; you press send, one post at a time. It works for one workspace and one of its websites on [SEOAIO](https://seoaio.org), so you sign in first; posts, links and progress stay on your computer. Licensed under Apache-2.0.*

## Tải về

Bản mới nhất nằm ở trang [Releases](https://github.com/seoaio/seoaio-desktop/releases/latest):

| Hệ điều hành | File | Cần |
|---|---|---|
| macOS 13 trở lên, chip Intel hoặc Apple | `seoaio-desktop-macos.zip` | |
| Windows 10 hoặc 11, 64-bit | `seoaio-desktop-windows.zip` | WebView2 (có sẵn trên Windows 11) |
| Linux, x86-64 | `seoaio-desktop-linux.tar.gz` | `libwebkit2gtk-4.1`, GNOME Keyring hoặc Secret Service khác |

So mã kiểm tra với `SHA256SUMS.txt` trên cùng trang. Bản macOS được ký bằng Developer ID của CONNECT 358 COMPANY LIMITED và đã được Apple công chứng, nên mở được ngay. Bản Windows chưa được ký, nên lần đầu mở Windows sẽ hỏi lại: bấm **Thêm thông tin** rồi **Vẫn chạy**.

## Cập nhật

Khi mở và khi bạn bấm **Kiểm tra cập nhật** trong Cài đặt, ứng dụng đọc danh sách phiên bản trên GitHub (`api.github.com/repos/seoaio/seoaio-desktop/releases`). Ứng dụng không kiểm tra theo giờ, và chỉ tải bản mới khi bạn bấm **Cập nhật ngay**.

- Có bản mới hơn: một dòng báo ở đầu trang với nút **Cập nhật ngay**, **Tải bản mới** (mở gói cho hệ điều hành của bạn trong trình duyệt), **Xem thay đổi** và **Để sau**.
- Bản mới có ghi `[bắt buộc]` hoặc `[required]` trong ghi chú phát hành: ứng dụng khoá lại cho tới khi cài bản mới. Bỏ qua một bản bắt buộc rồi cài bản sau cũng vẫn phải cập nhật. Dữ liệu đang mở không mất.
- Bản nháp (draft) và bản thử (pre-release) không được tính.

**Cập nhật ngay** (từ bản 1.2.0) hỏi lại trước, rồi:

1. Đọc lại danh sách trên GitHub; giao diện không chọn được tải gì.
2. Tải `SHA256SUMS.txt` và `SHA256SUMS.txt.sig`, kiểm tra chữ ký ed25519 bằng khoá công khai nằm sẵn trong ứng dụng (`internal/update/signature.go`). Chữ ký phủ cả số phiên bản, nên gói của bản này không giả làm bản khác được. Khoá bí mật không nằm trên GitHub, nên người chiếm được tài khoản GitHub cũng không đẩy được bản giả vào máy người dùng.
3. Tải gói của hệ điều hành này (tối đa 300 MB) và so mã SHA-256 với dòng đã ký.
4. Giải nén vào thư mục ẩn cạnh ứng dụng: chỉ lấy ứng dụng, chỉ nhận file và thư mục thường, không đường dẫn nào ra ngoài.
5. Trên macOS, `codesign` kiểm tra mọi file mang chữ ký Developer ID của team `VMWF872JPJ` cho `vn.seoaio.desktop`, và Gatekeeper (`spctl`) kiểm tra Apple đã công chứng. File do ứng dụng tự tải không bị macOS đánh dấu là tải từ mạng, nên phải kiểm tra ở bước này.
6. Thay ứng dụng: trên macOS thay cả gói `.app`; trên Windows đổi tên `SEOAIO.exe` đang chạy thành `SEOAIO.exe.old` (bản mới xoá nó khi mở); trên Linux thay file chạy. Hỏng ở bước nào thì ứng dụng cũ vẫn nguyên.
7. Mở bản mới rồi thoát. Bản mới đợi bản cũ thoát hẳn (tối đa 30 giây) rồi mới mở cửa sổ, vì hai bản không được chạy cùng lúc.

Ứng dụng phải nằm ở thư mục bạn ghi được. Trên macOS, ứng dụng mở thẳng từ thư mục tải về chạy từ một bản sao chỉ đọc (App Translocation); khi đó hãy kéo ứng dụng vào Applications trước. Bản phát hành chưa được ký thì chỉ có nút **Tải bản mới**: tải về, thoát ứng dụng, thay ứng dụng cũ bằng bản mới rồi mở lại. Dữ liệu nằm riêng nên vẫn giữ nguyên.

## Ba phần

| Phần | Làm được gì |
|---|---|
| Đăng bài | Soạn một nội dung, viết phần mở đầu riêng cho từng website, cảnh báo khi các bài trùng nhau từ 80%. Website WordPress của bạn: tạo bài qua REST API sau khi xác nhận. Nơi khác: mở trang trong trình duyệt và copy tiêu đề, văn bản, HTML, link, tag. Khung **Chat với AI** cạnh bài nhờ Claude Code, Cursor hoặc Antigravity trên máy bạn viết và sửa bài, xem [Công cụ AI trên máy](#công-cụ-ai-trên-máy). |
| Directory | 657 nơi đặt link có sẵn. Mỗi dòng chỉ có logo, tên, tên miền, loại, trạng thái và các nút; quy định của nơi đó hiện khi rê chuột lên tên, ngày đổi trạng thái hiện khi rê chuột lên trạng thái. Lọc theo loại; lĩnh vực, quốc gia, phí và cách đăng nằm trong nút **Bộ lọc**. Thêm nơi của riêng bạn, nhập và xuất CSV. Mỗi website có hồ sơ để copy và trạng thái riêng ở từng nơi; hồ sơ chưa có email riêng thì dùng email của người đã cho ứng dụng đăng nhập SEOAIO. Nút **Đăng ký hộ** mở trang của nơi đó và điền sẵn form, xem [Đăng ký hộ](#đăng-ký-hộ). Nút **AI viết bài** nhờ AI của SEOAIO viết cho đúng nơi đó, từ hồ sơ website hoặc từ một bài của bạn, tính bằng credit, hoặc nhờ công cụ AI trên máy bạn, không tính credit. 61 nơi nhận bài qua API có nút **Đăng bài**. Nút **Tài khoản** giữ các tài khoản ở từng nơi cho từng website, xem [Tài khoản ở nơi đặt link](#tài-khoản-ở-nơi-đặt-link). |
| Theo dõi link | Kiểm tra link còn không, dofollow hay nofollow. Vắng hai lần liên tiếp mới tính là mất. Trang bị lỗi thì giữ kết quả cũ. Gửi link lên trang Backlink của SEOAIO sau khi xem lại. |

## Đăng nhập SEOAIO

Bắt buộc. Chưa đăng nhập thì ứng dụng chỉ hiện màn hình đăng nhập và không đọc dữ liệu của phần nào. Bấm **Đăng nhập bằng trình duyệt** (địa chỉ SEOAIO nằm trong mục thu gọn, chỉ đổi khi bạn tự chạy SEOAIO). Cách làm giống các ứng dụng desktop khác (OAuth cho ứng dụng cài trên máy, RFC 8252, có PKCE theo RFC 7636):

1. Ứng dụng mở một cổng trên `127.0.0.1`, chỉ trình duyệt trên máy này gọi được, và mở trang `/app/desktop` của SEOAIO.
2. Người dùng đăng nhập SEOAIO trên trình duyệt như thường, chọn không gian làm việc và bấm **Cho phép**.
3. Trình duyệt quay về `127.0.0.1` với mã dùng một lần (5 phút). Ứng dụng đổi mã cùng chuỗi bí mật nó giữ riêng để lấy khoá. Khoá nằm trong keychain, không nằm trong `seoaio.db`.

Khoá này làm việc **với đúng quyền của người đã đồng ý**: đọc website, đọc số credit, thêm link đã đặt và nhờ AI viết bài cho nơi đặt link (trừ credit của không gian làm việc); không đăng bài, không quản lý thành viên, thanh toán hay API key. Đổi vai trò trên SEOAIO thì quyền của ứng dụng đổi theo; rời không gian làm việc hoặc bị khoá tài khoản thì khoá thôi dùng được. Mỗi người được tối đa 10 máy trong một không gian làm việc và có thể đăng xuất từng máy ở trang Nhà phát triển trên website.

### Không gian làm việc và website

Mỗi lần mở và khi bấm **Tải lại**, ứng dụng đọc tên không gian làm việc, các website và số credit trên SEOAIO (`GET /key`, `GET /sites`). Danh sách website được lưu lại trong `seoaio.db`.

- Chọn một website để làm việc. Không gian chỉ có một website thì ứng dụng chọn sẵn; chưa có website nào thì có nút mở trang thêm website trên SEOAIO. Đổi website ở đầu thanh bên; ứng dụng nhớ website đã chọn cho từng không gian làm việc.
- Bài viết, link theo dõi, hồ sơ directory và tiến độ directory thuộc về website đang chọn. Đổi website thì các trang đọc lại; nội dung chưa lưu thì ứng dụng hỏi trước.
- Tên không gian làm việc và số credit nằm ở nút tài khoản cuối thanh bên. Bấm vào thì mở menu: **Cài đặt** (⌘, trên macOS, Ctrl+, trên Windows và Linux), **Credit**, **Tải lại credit và website**, **Ngôn ngữ**, **Trợ giúp** (mở SEOAIO trên web, kiểm tra cập nhật, báo lỗi trên GitHub) và **Đăng xuất**. Cài đặt mở thành cửa sổ riêng với các mục Tài khoản (kèm nút **Nạp credit** mở trang thanh toán trên web), Giao diện, Công cụ AI, Tài khoản đăng bài, Quyền riêng tư và Cập nhật; trang đang làm dở bên dưới vẫn giữ nguyên.
- Không kết nối được SEOAIO thì ứng dụng vẫn mở với danh sách website đã lưu; nút tài khoản báo *Ngoại tuyến* thay cho số credit, menu ghi rõ lý do.
- SEOAIO báo khoá đã bị thu hồi thì ứng dụng xoá khoá, quên không gian làm việc và quay về màn hình đăng nhập kèm lý do.
- Dữ liệu từ bản cũ (trước khi bắt buộc đăng nhập) chưa thuộc website nào. Ứng dụng đếm và hỏi; chỉ khi bấm **Chuyển vào …** mới chuyển: link và hồ sơ đi theo website có cùng tên miền, phần còn lại vào website đang chọn.
- Muốn làm việc với không gian khác: đăng xuất rồi đăng nhập lại và chọn không gian đó trong trình duyệt.

Gửi link: trang Theo dõi link có nút **Gửi lên SEOAIO**. Ứng dụng lấy các link của website đang chọn, đọc danh sách website trên SEOAIO, xếp mỗi link vào website nó trỏ về và cho xem trước. Bấm gửi mới thêm vào trang Backlink; link SEOAIO đã có thì bỏ qua.

### Tài khoản ở nơi đặt link

Mỗi nơi trong Directory có nút **Tài khoản** (biểu tượng chìa khoá), kèm số tài khoản đã lưu cho website đang chọn. Tài khoản do **Đăng ký hộ** tạo nằm ở đây; tài khoản bạn tự đăng ký thì thêm bằng tay. Mỗi tài khoản có nút **Đăng nhập hộ**, và nút **Đăng ký hộ** cho tài khoản đã lưu nhưng chưa tạo xong ở nơi đó.

- Mỗi tài khoản có tên đăng nhập, email đăng ký (lấy sẵn email trong hồ sơ của website), mật khẩu và ghi chú. Nút **Tạo mật khẩu mạnh** tạo 20 ký tự gồm chữ thường, chữ hoa, số và ký hiệu, bỏ các ký tự dễ nhầm như 0, O, 1, l, I.
- Mật khẩu nằm trong keychain (`place-account:<id>`), không nằm trong `seoaio.db` và không gửi lên SEOAIO. Sau khi lưu, giao diện không đọc lại được mật khẩu: nút **Chép mật khẩu** để phần Go đưa thẳng vào bộ nhớ tạm. Bộ nhớ tạm không tự xoá. Sửa tài khoản mà để trống mật khẩu thì giữ mật khẩu cũ. Có thể không lưu mật khẩu khi bạn đăng nhập nơi đó bằng Google hay GitHub.
- Tài khoản thuộc về website đang chọn: website khác trong cùng không gian làm việc không thấy. Một tên đăng nhập chỉ lưu một lần ở mỗi nơi cho mỗi website, không phân biệt chữ hoa chữ thường.
- **Gói Free** lưu được một tài khoản ở mỗi nơi cho mỗi website. **Gói trả phí** lưu được tới 50. Ứng dụng biết gói qua `GET /key` mỗi lần mở và khi bấm Tải lại; ngoại tuyến thì dùng gói của lần đọc trước. Khi đã đủ, hộp tài khoản có nút **Xem các gói** mở trang thanh toán trên web và **Kiểm tra lại** để đọc gói lần nữa sau khi nâng. Hết gói trả phí thì các tài khoản đã lưu vẫn còn, sửa và xoá được, chỉ không thêm được nữa.
- Xoá tài khoản chỉ xoá trên máy này; tài khoản ở nơi đó vẫn còn. Xoá một nơi của riêng bạn thì xoá luôn tài khoản và mật khẩu của nó ở mọi website.

Tên gói hiện ở nút tài khoản cuối thanh bên và ở Cài đặt › Tài khoản.

### Đăng ký hộ

Mỗi nơi có nút **Đăng ký hộ**; khi website đã có tài khoản ở nơi đó và form đăng ký đã gửi (hoặc bạn tự thêm tài khoản), nút thành **Đăng nhập hộ**.

1. Chưa có tài khoản thì ứng dụng tạo một: email trong hồ sơ website, tên đăng nhập lấy từ tên website (chữ không dấu và số, 4 tới 20 ký tự) và mật khẩu mạnh 20 ký tự lưu trong keychain. Hồ sơ chưa có email thì dùng email tài khoản SEOAIO; không có cả hai thì không mở gì. Ứng dụng chỉ tạo tài khoản khi nơi đó chưa có tài khoản nào cho website, nên không vượt giới hạn của gói; tài khoản thứ hai trở đi thì thêm bằng tay.
2. Ứng dụng mở Chrome, Edge, Brave hoặc Chromium (cái nào tìm thấy trước) bằng một hồ sơ riêng trong thư mục dữ liệu (`Browser`), tách khỏi trình duyệt bạn hay dùng; đăng nhập ở các nơi được giữ lại trong hồ sơ này. Ứng dụng điều khiển trình duyệt đó qua DevTools Protocol, chỉ qua cổng trên chính máy này (127.0.0.1).
3. Trên trang của nơi đó: chưa thấy form thì viền xanh nút đăng ký và tự mở nút đầu tiên trên cùng trang, một lần. Thấy form thì điền các ô còn trống: email, tên đăng nhập, mật khẩu, tên, website, mô tả ngắn, mô tả dài, tiêu đề, người đại diện, điện thoại, địa chỉ, lĩnh vực và ô tải logo (file logo trong hồ sơ). Bài AI đã viết cho nơi đó, nếu có, thay tiêu đề và mô tả. Ô đã điền viền xanh, ô bắt buộc còn trống viền cam, và một ô nhỏ góc dưới trang nói còn phải làm gì.
4. Bạn xem lại, giải CAPTCHA, tự đánh dấu đồng ý điều khoản và tự bấm gửi (hoặc để ứng dụng làm, xem dưới). Khi form được gửi, nơi đó chuyển sang *Đã gửi* với ngày hôm nay (nếu đang là *Chưa gửi*).

**Đăng nhập hộ** mở cùng trình duyệt đó nhưng chỉ tìm form đăng nhập: chưa thấy thì tự mở link đăng nhập của nơi đó một lần (kể cả trên tên miền phụ của họ), thấy thì điền tên đăng nhập hoặc email và mật khẩu đã lưu. Form đăng ký, form nhận tin và form đổi mật khẩu trên trang được để yên. Bạn giải CAPTCHA và tự bấm đăng nhập; việc này không đổi trạng thái của nơi đó. Trang nào không có đường đăng nhập (nhiều danh bạ chỉ có form gửi) thì ứng dụng điền luôn form gửi website. Đăng nhập xong, form gửi website ở nơi đó được điền như khi đăng ký hộ. Nơi chỉ đăng nhập qua Google, GitHub hay trang khác thì ứng dụng nói rõ và bạn tự bấm nút của họ; mật khẩu đã lưu không được điền ở trang khác.

**Tự đồng ý điều khoản và tự bấm gửi** là ô đánh dấu ở cột phải trang Directory, mặc định tắt. Khi bật, bấm **Đăng ký hộ** hoặc **Đăng nhập hộ** ở một nơi thì ứng dụng còn làm thay bạn hai việc cuối:

- Đánh dấu ô đồng ý điều khoản, chính sách của nơi đó. Ô nhận tin, khuyến mại, ghi nhớ đăng nhập thì để nguyên.
- Đếm ngược 5 giây rồi bấm gửi. Bấm **Dừng** ở ô góc dưới trang, hoặc gõ vào form, thì việc gửi dừng lại hay đếm lại từ đầu.

Ứng dụng dừng và nói rõ lý do khi trang có CAPTCHA chưa giải (bạn giải xong thì ứng dụng gửi tiếp), khi còn ô bắt buộc hoặc lựa chọn chưa có, khi form có trả tiền, và khi không chắc nút nào là nút gửi hay form dùng để làm gì. Mỗi form chỉ được gửi một lần; nơi đó không nhận thì bạn xem lỗi và tự gửi lại. Nơi đó chỉ thành *Đã gửi* khi form đã biến mất sau lúc gửi. Email xác nhận của nơi đó vẫn do bạn mở.

Dù bật hay tắt, ứng dụng **không bao giờ** giải CAPTCHA, điền ô bị ẩn (thường là bẫy máy), sửa ô bạn đã gõ hay làm nhiều nơi một lượt. Script điền chạy trong một vùng riêng của trang (isolated world): script của trang không đọc được thông tin của bạn và không gọi về được ứng dụng. Script chỉ điền trên đúng tên miền của nơi đó; form nhúng từ tên miền khác thì không điền.

### AI viết bài cho từng nơi

Ở mỗi nơi trong phần Directory có nút **AI viết bài**. Chọn viết từ **Hồ sơ website** (mặc định, không cần có bài: AI viết về website từ tên, lĩnh vực, mô tả ngắn và mô tả dài trong hồ sơ) hoặc từ một **Bài viết** đã soạn cho website đang chọn, ghi thêm mong muốn nếu cần (ví dụ giọng văn), rồi:

1. **Giá hiện ngay**: nửa giây sau khi mở hoặc sau lần sửa cuối, ứng dụng gửi nơi đăng (tên, địa chỉ, loại, ngôn ngữ, định dạng, giới hạn độ dài, quy định, chủ đề), hồ sơ hoặc bài, và mong muốn để SEOAIO tính giá (`POST …/placement-drafts/estimate`). Bước này không viết gì và không trừ credit. Ứng dụng hiện số credit dự kiến và mức tối đa; số dư không đủ mức tối đa thì không cho viết. Viết từ hồ sơ thì độ dài là 1.200 ký tự cho danh bạ website, 1.500 cho ra mắt sản phẩm, hỏi đáp, cộng đồng và diễn đàn, 3.000 cho blog, không quá giới hạn của nơi đó.
2. **Viết · tối đa N credit**: chỉ chạy với mã xác nhận của đúng lần tính giá đó (đổi nguồn, mong muốn hay nơi đăng thì giá được tính lại). SEOAIO giữ credit tối đa, viết bài theo ngôn ngữ, định dạng, độ dài và quy định của nơi đó, chỉ dùng tối đa một link, rồi chỉ trừ theo số ký tự đã viết.
3. Ứng dụng chờ kết quả bằng cách hỏi SEOAIO, mỗi lần SEOAIO giữ câu trả lời tối đa 20 giây (`GET /tasks/{id}?wait=20`), tối đa 15 lần. Bài được lưu vào `seoaio.db` ngay khi SEOAIO bắt đầu viết, nên đóng ứng dụng giữa chừng thì mở lại và bấm **Chờ tiếp**. Một bài cho một nơi đang được viết thì không viết thêm lần nữa.

Bài AI viết hiện kèm số ký tự so với giới hạn của nơi đó; bạn copy tiêu đề và nội dung rồi tự dán lên, để **Đăng ký hộ** điền vào form, hoặc đăng bằng nút **Đăng bài** nếu nơi đó có API.

### Khung soạn thảo

Phần Đăng bài có khung soạn thảo lớn (`frontend/src/editor`, dùng [Tiptap](https://tiptap.dev), MIT): thấy ngay tiêu đề, danh sách, bảng và link như khi đăng, có nút **Toàn màn hình** (Esc để thu nhỏ), số từ và số ký tự; ⌘S hoặc Ctrl+S để lưu.

- Bài vẫn lưu bằng Markdown, và mở một bài ra không làm bài đó thay đổi. Nút **Markdown** cho sửa trực tiếp.
- Dán Markdown (ví dụ từ một công cụ AI) thì khung tự định dạng. Trong ô bảng chỉ có chữ, vì Markdown không chứa được danh sách hay tiêu đề trong ô.
- Bài có HTML riêng, hoặc cú pháp mà khung không giữ được nguyên vẹn, chỉ sửa ở dạng Markdown.
- Ảnh từ máy chủ khác chỉ hiện chữ mô tả, vì ứng dụng không tải gì từ ngoài vào cửa sổ.

### Công cụ AI trên máy

Ngoài AI của SEOAIO, bạn chọn được công cụ AI mình đã có: **Claude Code** (`claude`), **Cursor** (`cursor-agent`) hoặc **Antigravity** (`agy`). Có ở hai chỗ:

- **Đăng bài › Chat với AI**: bài viết bên trái, cuộc trò chuyện bên phải (`frontend/src/chat`, `internal/assistant/chat.go`). Nhắn để viết bài mới, sửa bài hoặc hỏi ý kiến; bôi đen một đoạn thì tin nhắn nói về đoạn đó. Thay đổi vào bài ngay, mỗi lần có danh sách chỗ đã sửa và nút **Hoàn tác**; chỉ bạn bấm Lưu.
- **Directory › AI viết bài**: mục *Viết bằng* có SEOAIO (mặc định, tính credit) và ba công cụ trên (không tính credit). Bài được lưu cho nơi đó như bài của SEOAIO, nên **Đăng ký hộ** và **Đăng bài** dùng được ngay. Bài SEOAIO đang viết dở thì không bị ghi đè.

**Luật viết bài** nằm ở `internal/assistant/prompt.go`. Bài mới có dạng và độ dài theo điều người đọc cần:

| Loại bài | Khung | Độ dài (từ) |
| --- | --- | --- |
| Hướng dẫn | Cần chuẩn bị gì, các bước đánh số, lỗi hay gặp, mẹo | 1.500–2.500 |
| Định nghĩa "X là gì" | Định nghĩa ngay câu đầu, cách hoạt động, phân loại, cách dùng, dễ nhầm với gì | 1.500–2.500 |
| Danh sách "top" | Tiêu chí chọn, bảng so sánh ở đầu, từng mục cùng một cấu trúc, chọn theo nhu cầu | 2.000–3.500 |
| So sánh A và B | Kết luận ngắn ở đầu, bảng, từng tiêu chí, ai nên chọn bên nào | 2.000–3.000 |
| Đánh giá | Kết luận, bảng thông tin nhanh, ưu, nhược, lựa chọn khác, hợp với ai | 1.500–2.500 |
| Dịch vụ, sản phẩm | Người mua được gì, quy trình, hợp với ai, cần biết gì trước khi mua | 800–1.500 |
| Khác | Bài chuyên sâu | 2.000–3.000 |

- Mọi bài mới: tiêu đề tối đa 60 ký tự; 40–60 từ đầu trả lời thẳng câu hỏi chính; 5–8 mục H2; ít nhất một bảng khi có thứ để so; 3–5 câu hỏi thường gặp. Không bịa trải nghiệm, số liệu, giá hay link.
- Ô **Độ dài** đặt số từ cố định (1.000–5.000). Hai ô này nằm trong nút tuỳ chọn ở đầu khung chat.
- Ô **Luật riêng của website** (tối đa 3.000 ký tự, lưu trên máy, mỗi website một bộ) áp dụng cho mọi bài do ba công cụ này viết, kể cả bài cho nơi đặt link. AI của SEOAIO không nhận các luật này.
- Bài cho nơi đặt link theo loại của nơi đó, và quy định của nơi đó đứng trước mọi yêu cầu khác.

Khung và độ dài được đối chiếu ngày 28/12/2026 với 42 bài công khai trên blog của WriAI: bài tiếng Việt dài 1.145–5.266 từ (giữa: khoảng 1.900), bài tiếng Anh 1.580–3.524 từ (giữa: khoảng 2.700); bài nào cũng có bảng và phần hỏi đáp. Câu chữ của luật là của SEOAIO.

**Cuộc trò chuyện**: mỗi tin nhắn gửi kèm bài như đang có, đoạn đang chọn và tối đa 20 tin trước. Công cụ chỉ trả về những đoạn cần thay, nên sửa nhỏ mất vài giây; bài mới thì trả về cả bài. Đoạn nào không có đúng một lần trong bài thì ứng dụng hỏi lại công cụ một lần, vẫn sai thì để nguyên và báo. Bạn sửa tiếp trong lúc AI viết được: đoạn sửa được áp vào bài mới nhất, còn cả bài mới thì chờ bạn bấm **Đưa vào bài**. Chữ hiện dần khi viết với Claude Code (và Antigravity, chưa thử); Cursor chỉ hiện khi xong. Cuộc trò chuyện giữ tới khi thoát ứng dụng, không lưu xuống đĩa.

Cách làm việc:

1. Ứng dụng tìm chương trình của công cụ trong `PATH` và các thư mục cài thường gặp, rồi hỏi chính nó đã đăng nhập chưa (`claude auth status`, `cursor-agent status`, `agy login --status`). Việc này chỉ chạy khi bạn mở phần chọn công cụ hoặc Cài đặt › Công cụ AI.
2. **Đăng nhập** chạy lệnh đăng nhập của chính công cụ (`claude auth login`, `cursor-agent login`, `agy login`); công cụ tự mở trình duyệt. SEOAIO không đọc, không lưu và không gửi mật khẩu hay khoá của công cụ. Máy có nhiều tài khoản Claude Code (`~/.claude-<tên>`) thì chọn được tài khoản nào viết.
3. **Viết**: nội dung đi vào công cụ qua đầu vào chuẩn, không nằm trong tham số dòng lệnh. Công cụ chạy trong thư mục trống `Writer` của ứng dụng, ở chế độ chỉ trả lời: Claude Code tắt hết công cụ, hook và plugin; Cursor ở chế độ `ask`; Antigravity bị từ chối mọi quyền. Mỗi lần viết một bài, tối đa 10 phút, có nút **Dừng**.

Công cụ gửi nội dung tới hãng của nó và tính vào gói của bạn ở đó, theo điều khoản của hãng. Thứ được gửi: tin nhắn và cuộc trò chuyện, luật riêng của website, bài đang có, tên, địa chỉ và mô tả của website; với một nơi đặt link thì thêm thông tin và quy định của nơi đó.

### Đăng bài qua API

61 nơi trong danh sách nhận bài qua API, thuộc 15 loại. Ở các nơi này có nút **Đăng bài**:

1. **Kết nối tài khoản** một lần cho mỗi loại và mỗi máy chủ. Thứ bạn nhập chỉ đi tới nơi đó để kiểm tra; khoá nhận về nằm trong keychain, không gửi lên SEOAIO. Kết nối lại thì khoá cũ bị xoá. Danh sách tài khoản và nút ngắt kết nối nằm ở Cài đặt › Tài khoản đăng bài; ngắt kết nối chỉ xoá khoá trên máy, muốn thu hồi hẳn thì thu hồi ở nơi đó.
2. **Chọn bài**: bài AI đã viết cho nơi đó, hoặc **Dùng bài gốc** (không qua AI, không tốn credit, đổi sang định dạng của nơi đó). Sửa tiêu đề và nội dung ngay trong cửa sổ.
3. **Chọn nơi đến** nếu nơi đó có: chuyên mục của diễn đàn, blog, cộng đồng. Địa chỉ trong danh sách có `?category=` thì chuyên mục đó được chọn sẵn.
4. **Xem lại trước khi đăng**: ứng dụng lưu thay đổi rồi hiện đúng máy chủ nhận, tài khoản, nơi đến, tiêu đề, thẻ, nội dung và số ký tự sẽ gửi. Nơi đó từ chối điều gì (tiêu đề quá ngắn, quá dài, thiếu thẻ, bài dài quá giới hạn) thì ứng dụng báo trước, không gửi. Bài đã đăng ở đây rồi thì ứng dụng nói trước khi đăng lần nữa.
5. **Đăng**: chỉ chạy với mã xác nhận của đúng lần xem lại đó, một lần. Đổi bài, nơi đến hay tài khoản thì phải xem lại. Đăng xong, ứng dụng hiện địa chỉ bài, mã sửa bài (Rentry, Markdrop, BrewPage), ngày hết hạn (BrewPage) hoặc việc bài đang chờ duyệt (Discourse), và đánh dấu nơi đó là *Đã gửi* kèm địa chỉ bài nếu bạn chưa đánh dấu.

Nơi đăng không trả lời rõ (lỗi 5xx, mất kết nối giữa chừng, câu trả lời không đọc được) thì bài được ghi là *Không rõ* chứ không coi là chưa gửi: hãy xem trên nơi đó trước khi đăng lại. Nơi đó từ chối rõ ràng thì không ghi gì.

| Loại | Nơi | Kết nối bằng |
|---|---|---|
| Discourse | 44 diễn đàn | Trang cấp quyền của diễn đàn (User API Key): ứng dụng mở trang trong trình duyệt, bạn bấm Authorize rồi dán đoạn mã forum hiện. Đoạn mã được mã hoá bằng khoá RSA chỉ ứng dụng giữ, có hạn 30 phút. |
| WriteFreely | write.as, zenwriting.net, paper.wf, rant.li | Tên đăng nhập và mật khẩu, đổi ngay lấy khoá; không giữ mật khẩu |
| Lemmy | lemmy.world | Như WriteFreely |
| DEV, Hashnode, Qiita, GitHub Gist, Mastodon, Micro.blog | mỗi loại một nơi | Khoá API tạo ở trang cài đặt của nơi đó (nút *Lấy khóa* mở đúng trang) |
| Bluesky | bsky.app | Mật khẩu ứng dụng (không dùng mật khẩu chính), giữ trong keychain vì mỗi lần đăng phải đăng nhập lại |
| Tumblr | tumblr.com | Bốn khoá của một ứng dụng Tumblr bạn tạo (OAuth 1.0a) |
| Telegraph | telegra.ph | Tên tác giả: Telegraph tạo một mã tác giả mới khi bạn bấm Kết nối |
| Markdrop, Rentry, BrewPage | mỗi loại một nơi | Không cần: trang ẩn danh, ai có địa chỉ cũng xem được |

WordPress.com, bản demo của HedgeDoc và TidyPub có trong danh sách nhưng vẫn đăng bằng tay: WordPress.com chỉ cấp khoá cho ứng dụng đăng ký có giữ bí mật, ứng dụng mã nguồn mở không giữ được; bản demo của HedgeDoc không nhận ghi chú khi chưa có tài khoản và xoá hằng ngày; TidyPub không có API.

Bản phát hành có thể đặt sẵn địa chỉ SEOAIO khi build: `wails build -ldflags "-X seoaio/desktop/internal/seoaio.DefaultServer=https://..."`. Khi tự chạy SEOAIO trên máy (`http://localhost:3000`), đánh dấu ô *SEOAIO chạy trên máy này hoặc trong mạng nội bộ*.

## Quy tắc không được phá

1. **Không tự gửi gì.** `internal/confirm` phát mã dùng một lần cho đúng nội dung và nơi nhận đã xem, có hạn 15 phút. Chỉ bốn chỗ ghi ra ngoài: `wordpress.Send` cho một bài, `seoaio.Client.AddLinks` cho một lô link đã xem, `seoaio.Client.WriteDraft` cho một bài đã xem giá, và `publish.Client.Send` cho một bài đã xem lại ở một nơi có API; cả bốn chỉ chạy khi có xác nhận đó. `publish.Client.SignIn` chỉ chạy khi người dùng bấm Kết nối. `seoaio.Client.EstimateDraft` gửi hồ sơ hoặc bài để SEOAIO tính giá nhưng không ghi gì, và chỉ chạy khi hộp AI viết bài đang mở. Bài, website, tài khoản, tag hay danh sách link thay đổi thì phải xem lại từ đầu. Ngoài ra chỉ có đăng nhập và đăng xuất SEOAIO, khi người dùng bấm.
2. **Không có** lịch gửi, nút gửi hàng loạt hay giải captcha. **Đăng ký hộ** chỉ điền form trong trình duyệt riêng của SEOAIO, cho một nơi, khi người dùng bấm; người dùng tự đánh dấu đồng ý và tự bấm gửi, trừ khi họ đã bật *Tự đồng ý điều khoản và tự bấm gửi*: khi đó script gửi form của đúng nơi vừa bấm, một lần, sau 5 giây đếm ngược có nút dừng. Riêng Telegraph không có cách đăng nào khác ngoài một mã tác giả do API của nó tạo; mã này chỉ được tạo khi người dùng bấm Kết nối.
3. **Dữ liệu chỉ ở máy người dùng.** Ứng dụng chỉ gọi website WordPress của họ, các trang trong phần Theo dõi link, SEOAIO khi mở ứng dụng, khi người dùng bấm Tải lại, đăng nhập, gửi link, mở hộp AI viết bài (để tính giá) hoặc nhờ AI viết bài, hoặc đăng xuất (chỉ đọc không gian làm việc, website và credit, trừ lúc gửi link và nhờ viết bài), các nơi có API khi người dùng bấm Kết nối, Tải lại danh sách hoặc Đăng, trang của một nơi trong trình duyệt riêng khi người dùng bấm Đăng ký hộ hoặc Đăng nhập hộ, công cụ AI trên máy khi người dùng mở phần chọn công cụ, đăng nhập hoặc nhờ viết (chính công cụ gửi nội dung tới hãng của nó), và GitHub để đọc danh sách phiên bản và, khi người dùng bấm Cập nhật ngay, tải bản mới (chỉ đọc, xem [Cập nhật](#cập-nhật)). Không có thống kê sử dụng.
4. **Không gọi địa chỉ nội bộ**, trừ website mà người dùng đã đánh dấu là chạy trên máy hoặc mạng nội bộ.

`internal/rules` đọc mã nguồn để kiểm tra các quy tắc này, ví dụ chỉ `wordpress.go`, `seoaio/api.go` và `publish/send.go` được dùng `POST`, chỉ `seoaio/signin.go` được mở cổng nghe, chỉ `bridge/host.go` (mở thư mục), `update/system.go` (`codesign`, `spctl` và mở bản mới), `browser/launch.go` (mở trình duyệt riêng của SEOAIO) và `assistant/run.go` (chạy công cụ AI của người dùng) được chạy chương trình khác, chỉ `browser/devtools.go` được mở websocket và chỉ tới chính máy này, và không file nào dùng bộ hẹn giờ. `TestWhatTheInterfaceCanCall` liệt kê mọi hàm giao diện gọi được. Nếu một test ở đây hỏng, hãy sửa mã chứ đừng nới test.

## Dữ liệu nằm ở đâu

| Hệ điều hành | Thư mục chứa `seoaio.db` |
|---|---|
| macOS | `~/Library/Application Support/SEOAIO` |
| Windows | `%AppData%\SEOAIO` |
| Linux | `~/.config/SEOAIO` |

Mật khẩu ứng dụng WordPress, khoá SEOAIO, khoá của các tài khoản đăng bài (`publish:<id>`) và mật khẩu của tài khoản ở nơi đặt link (`place-account:<id>`) nằm trong keychain của hệ điều hành, tên dịch vụ `SEOAIO Desktop`. Trên Linux cần một dịch vụ Secret Service như GNOME Keyring; nếu không có, ứng dụng báo lỗi và không lưu mật khẩu ở chỗ khác.

Sao lưu: đóng ứng dụng rồi copy thư mục trên. Mật khẩu không đi theo.

Đặt biến `SEOAIO_DATA_DIR` để chạy thử với một thư mục khác.

## Build

Cần Go 1.27.5, Node 22.22.2 trở lên và Wails 2.17.4:

```sh
export GOTOOLCHAIN=go1.27.5
go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.4
wails doctor
```

| Đích | Cần thêm | Lệnh | Kết quả trong `build/bin` |
|---|---|---|---|
| macOS 13 trở lên | Xcode Command Line Tools | `wails build -clean` | `SEOAIO Desktop.app` |
| macOS, chip Intel và Apple | như trên | `wails build -clean -platform darwin/universal` | `SEOAIO Desktop.app` |
| Windows 10/11 | WebView2 trên máy người dùng | `wails build -clean -platform windows/amd64` | `SEOAIO.exe` |
| Linux | `libgtk-3-dev`, `libwebkit2gtk-4.1-dev`, build ngay trên Linux | `wails build -clean -tags webkit2_41` | `SEOAIO` |

Bản cho Windows build được từ macOS hoặc Linux, không cần trình biên dịch C. Trên macOS, trình liên kết in cảnh báo `built for newer 'macOS' version`; cảnh báo này không ảnh hưởng vì ứng dụng yêu cầu macOS 13.

`-clean` xóa mọi thứ trong `build/bin`, nên hãy chép bản build trước đi nơi khác.

### Phát hành

1. Tăng `info.productVersion` trong `wails.json` và `Version` trong `internal/bridge/bridge.go`; test kiểm tra hai số này trùng nhau.
2. Gắn tag trùng phiên bản đó, ví dụ `git tag v1.0.2 && git push origin v1.0.2`.
3. GitHub Actions (`.github/workflows/release.yml`) build bản Windows và Linux, đặt sẵn địa chỉ `https://seoaio.org`, rồi đăng lên Releases kèm `SHA256SUMS.txt`, ở dạng nháp (draft) mà ứng dụng không thấy.
4. Bản macOS được build trên máy Mac có Developer ID (`./release.sh` với các biến ký ở dưới), rồi đưa lên cùng bản phát hành. Sau đó `SHA256SUMS.txt` được tính lại từ mọi gói trên bản phát hành.
5. Khi đã đủ ba gói, tính lại `SHA256SUMS.txt` từ chính các gói đó và ký bằng khoá của bản phát hành: `go run ./scripts/signsums sign <file khoá> <phiên bản> SHA256SUMS.txt`, kiểm tra bằng `go run ./scripts/signsums check <phiên bản> SHA256SUMS.txt`, rồi đưa `SHA256SUMS.txt` và `SHA256SUMS.txt.sig` lên và mới công bố bản phát hành (bỏ dạng nháp). Nhờ vậy người dùng chỉ thấy bản mới khi bản đó đã cài được bằng **Cập nhật ngay**; một bản đã công bố mà chưa có chữ ký thì ứng dụng chỉ mời tải về. Gói nào được build lại (ví dụ chạy lại CI) thì phải ký lại. Khoá mới tạo bằng `go run ./scripts/signsums new <file khoá>`; nửa công khai thêm vào `internal/update/signature.go` trong một bản được ký bằng khoá cũ.
6. Khi bản cũ không còn dùng được nữa (ví dụ SEOAIO đổi API), ghi `[bắt buộc]` vào ghi chú của bản phát hành, ví dụ `gh release edit v1.0.2 --notes-file notes.md`. Mọi bản cũ hơn sẽ khoá lại cho tới khi cập nhật, nên chỉ đánh dấu khi thật cần.

Muốn build trên máy Mac thì chạy `./release.sh` (địa chỉ khác: `./release.sh https://...`); kết quả nằm trong `build/release`. Mỗi gói chứa thư mục `SEOAIO Desktop` gồm ứng dụng, `LICENSE`, `NOTICE` và `THIRD_PARTY_NOTICES.md` (`scripts/pack.sh`). Bản build dùng `-trimpath`, nên file chạy không chứa đường dẫn trên máy build.

Để macOS mở app mà không báo "Apple could not verify", hãy ký bằng Developer ID rồi gửi Apple công chứng (notarize). Trước khi chạy `./release.sh`, đặt các biến sau (`scripts/sign-macos.sh` sẽ dùng):
- `SEOAIO_SIGN_IDENTITY`: chứng thư dùng để ký, ví dụ `Developer ID Application: Tên (TEAMID)`.
- `SEOAIO_NOTARY_KEY`, `SEOAIO_NOTARY_KEY_ID`, `SEOAIO_NOTARY_ISSUER`: khoá API App Store Connect (file `.p8`), mã khoá và mã người cấp.

Không đặt các biến này thì app chỉ có chữ ký tạm (ad-hoc). Đặt `SEOAIO_SIGN_IDENTITY=-` thì app được ký tạm nhưng có bật hardened runtime; dùng cách này để thử app trước khi ký thật.

## Phát triển

```sh
wails dev                        # ứng dụng thật, tự nạp lại khi sửa
cd frontend && npm ci
npm run mock                     # chỉ giao diện, dữ liệu giả: http://localhost:5199
```

Chế độ `mock` nhận `?theme=dark&lang=en`. Trên macOS, ứng dụng dùng engine của Safari, nên hãy xem giao diện bằng Safari chứ không chỉ Chrome.

Sau khi đổi hàm trong `internal/bridge`, chạy `wails generate module` để cập nhật `frontend/wailsjs`.

## Kiểm tra

```sh
export GOTOOLCHAIN=go1.27.5
go vet ./... && go test -race ./...
golangci-lint run ./...
govulncheck -scan module
node scripts/notices.mjs --check   # sau khi đổi thư viện: node scripts/notices.mjs
cd frontend && npm run typecheck && npm test && npm audit
```

Test Go không cần build giao diện trước, vì `frontend/dist/.keep` được giữ trong repo. Test dùng WordPress giả, trang web giả, máy chủ giả của 15 loại nơi đăng, keychain giả và database tạm.

## Cấu trúc

```
main.go              cửa sổ Wails
internal/bridge      các hàm giao diện được gọi
internal/confirm     mã xác nhận dùng một lần
internal/guard       HTTP client duy nhất, chặn địa chỉ nội bộ
internal/wordpress   REST API của WordPress
internal/seoaio      đăng nhập SEOAIO qua trình duyệt, không gian làm việc, website, credit, gửi link đã xem và nhờ AI viết bài cho nơi đặt link
internal/publish     đăng bài đã xem lại qua API của 15 loại nơi; send.go là file duy nhất gửi đi
internal/browser     tìm và mở trình duyệt riêng của SEOAIO, điều khiển nó qua DevTools Protocol trên máy này
internal/register    Đăng ký hộ: tài khoản, thông tin điền vào form và fill.js chạy trong trang
internal/assistant   chạy Claude Code, Cursor, Antigravity trên máy để viết bài; run.go là file duy nhất chạy chúng
internal/markup      đổi bài giữa Markdown, HTML và chữ thường, không gọi mạng
internal/adopt       chuyển dữ liệu cũ vào một website, chỉ khi người dùng bấm
internal/update      hỏi GitHub có bản mới không; khi bạn bấm, tải, kiểm tra chữ ký và thay ứng dụng
internal/post, directory, link, website, settings
internal/store       SQLite và migration
internal/secret      keychain
internal/rules       test đọc mã nguồn để giữ các quy tắc
frontend/src         React; mọi câu chữ nằm trong messages/vi.json và en.json
scripts              đóng gói bản phát hành, ký checksum (signsums), ghi giấy phép của thư viện, tải logo của các nơi (icons)
```

Danh sách nơi đặt link nằm trong `internal/directory/directories.json`, gồm hai phần:

- 80 mục của SEOAIO, mỗi mục có ngày mở thử địa chỉ (`checked`). Trước khi thêm một mục, mở địa chỉ để chắc chắn đó đúng là nơi ấy và ghi ngày vào `checked`.
- 577 mục lấy từ danh sách [backlink-launchpad](https://github.com/BoxiBoxi/backlink-launchpad) của Wriai (giấy phép MIT, bản tải ngày 23/12/2026; giấy phép nằm ở `internal/directory/third_party/backlink-launchpad` và trong `THIRD_PARTY_NOTICES.md`). Các mục này có `source: "backlink-launchpad"`, không có `checked`; mục nào danh sách gốc chưa kiểm chứng trang gửi hoặc quy định thì có `unverified`. 28 nơi trùng với danh sách của SEOAIO được gộp vào mục của SEOAIO; GetApp và Software Advice dùng chung một trang gửi nên thành một mục.
- `reached` là ngày một chương trình gửi một yêu cầu GET tới địa chỉ của mục và thấy trang trả lời trên chính trang đó (không chuyển sang tên miền khác, không phải trang bán tên miền). Không ai mở xem nội dung, nên `reached` không thay cho `checked`, và mục của SEOAIO không được có `reached`. Lần kiểm tra ngày 23/12/2026 (598 mục):
  - 499 mục còn trả lời và có `reached`. Trong đó 5 mục đổi địa chỉ theo trang mới của chính nơi đó (PeerPush, Notion Sites, Docdroid, Towards AI, và Anyfp nay là ToolTrove), và 38 mục có trang gửi do danh sách gốc ghi nay trả về 404 trong khi trang chủ vẫn trả lời, nên địa chỉ bắt đầu đổi thành trang chủ.
  - 21 mục bị bỏ: tên miền không còn (webtretho.vn, diendantinhoc.vn, startup.vnexpress.net, digitalmarkets.gartner.com, theaffiliatefix.com, forums.v7n.com, allthingsai.com, topapps.ai); hubpages.com chỉ công bố địa chỉ nội bộ; chứng chỉ của người khác hoặc hết hạn từ lâu (Squiber, Linkhay, AI Hunter); trang đã thành trang cờ bạc, bán tên miền hoặc của doanh nghiệp khác (FamousAITools, Diễn đàn Machine Learning cơ bản, AI Tool Hunt, Forum SEO TopX, AI Tools by Neil Patel, W&B Community); Strapi đã đóng diễn đàn; BetaPage và Toolfinder chuyển sang nơi đã có trong danh sách (PitchWall, Tool Finder).
  - 78 mục không có `reached` vì trang chặn máy kiểm tra (Cloudflare, Vercel), quá thời gian, lỗi TLS hoặc lỗi máy chủ; các mục này giữ nguyên.

Logo của các nơi nằm trong `frontend/src/directories/icons/<id>.png`, 64×64 điểm ảnh, tải bằng `go run ./scripts/icons` (thêm `-all` để tải lại tất cả). Script chỉ gửi GET tới địa chỉ công khai, lấy apple-touch-icon, rồi icon lớn nhất trong trang, rồi `/favicon.ico`, bỏ SVG và WebP; logo màu sáng được đặt trên nền tối để nhìn thấy. Ngày 23/12/2026 có 547 nơi có logo; nơi không có thì hiện chữ cái đầu. Logo thuộc về chủ của nó, xem `internal/directory/third_party/logos/NOTICE`.

## Giới hạn

- Bản Windows chưa được ký bằng chứng thư của nhà phát triển, nên Windows cảnh báo khi mở lần đầu. Bản macOS tự build mà không đặt `SEOAIO_SIGN_IDENTITY` chỉ có chữ ký tạm (ad-hoc), và macOS cũng sẽ cảnh báo.
- Bản Windows và Linux được build trên GitHub Actions nhưng chưa được chạy thử trên máy thật.
- Ứng dụng chỉ tự cài bản mới khi bạn bấm **Cập nhật ngay**, và chỉ từ bản 1.2.0; bản cũ hơn phải tải bằng tay một lần. Nút này chưa được chạy thử trên Windows và Linux thật. Trên Linux cần nhân 5.3 trở lên để bản mới đợi bản cũ thoát.
- Giới hạn tài khoản theo gói được kiểm tra trong ứng dụng, vì tài khoản chỉ nằm trên máy và mã nguồn mở: ai tự build lại thì bỏ được. SEOAIO trước bản ngày 23/12/2026 không báo gói; ứng dụng khi đó coi là gói Free.
- Không dùng được khi chưa từng đăng nhập SEOAIO. Đã đăng nhập mà mất mạng thì vẫn dùng được với danh sách website đã lưu.
- Link do JavaScript tạo ra sau khi tải trang không được nhìn thấy.
- Trang trả về 404 hoặc 410 tính là một lần vắng link.
- Bài viết chưa bấm Lưu sẽ mất khi đóng cửa sổ.
- **Đăng ký hộ** nhận ra ô theo tên, nhãn và chữ đứng trước ô, nên form lạ có thể có ô bị bỏ sót hoặc điền chưa đúng chỗ: luôn xem lại trước khi gửi. Cần Chrome, Edge, Brave hoặc Chromium. Mới chạy thử với trang giả trên Chrome không giao diện, chưa thử trên nơi thật.
- Bản 1.5.0 bỏ ghi chú ở từng nơi; ghi chú cũ vẫn nằm trong `seoaio.db` nhưng không còn hiện. Ghi chú của nơi do bạn thêm vẫn đi theo file CSV.
- Phần Tìm cuộc trò chuyện đã được gỡ từ bản 1.5.3; các cuộc trò chuyện đã lưu vẫn nằm trong `seoaio.db` nhưng không còn hiện.
- Email tài khoản SEOAIO cho hồ sơ cần SEOAIO bản từ 23/12/2026 tối trở đi; với bản cũ hơn, hồ sơ chỉ có email bạn điền.
- **AI viết bài** cần SEOAIO có tính năng viết bài cho nơi đặt link (bản từ 23/12/2026), và viết từ hồ sơ cần SEOAIO bản từ 23/12/2026 tối trở đi; SEOAIO cũ hơn sẽ báo lỗi. AI không kiểm chứng sự thật trong bài gốc, và độ dài có thể vẫn vượt giới hạn của nơi đăng sau lần rút gọn thứ hai; ứng dụng báo khi vượt. Quy định của nhiều nơi lấy từ danh sách gốc và có thể đã cũ.
- **Công cụ AI trên máy**: Claude Code đã viết thử thật ngày 28/12/2026. Cursor CLI 2026.12.23 và Antigravity CLI 1.6.4 mới thử tới bước đăng nhập và câu lệnh, phần nhận bài kiểm tra với chương trình giả. Cursor CLI có thể đã chuyển sang Grok Build (`cursor-agent update --channel grok`): lệnh vẫn chạy nhưng dùng tài khoản Grok, ứng dụng báo khi thấy vậy. Bản cũ của công cụ thiếu tham số thì ứng dụng nhắc cập nhật.
- **Đăng bài** được viết theo tài liệu API của từng nơi (đọc ngày 23/12/2026) và kiểm tra với máy chủ giả; chưa đăng thử lên nơi thật. Nơi nào đổi API thì sẽ báo lỗi, khi đó đăng bằng tay.
- Diễn đàn Discourse có thể tắt trang cấp quyền, hoặc chỉ cho thành viên đủ cấp tin cậy đăng bài hay đưa bài mới vào hàng chờ duyệt. Hashnode chỉ cho đăng qua API với gói Pro. Bluesky nhận tối đa 300 ký tự. Trang BrewPage tự xoá sau 30 ngày; trang Rentry, Markdrop chỉ sửa được bằng mã sửa bài ứng dụng hiện ra.
- SEOAIO mới mở xem 80 mục (ngày 21/12/2026). 577 mục từ backlink-launchpad chỉ được kiểm tra tự động (499 mục còn trả lời ngày 23/12/2026), chưa ai mở xem nội dung trang, và 449 mục trong số đó chính danh sách gốc cũng ghi là chưa kiểm chứng; ứng dụng hiện nhãn *Chưa kiểm chứng* cho các mục này. Trang chủ trả lời không có nghĩa là nơi đó còn nhận bài.
- Lĩnh vực và mức phí của các mục từ backlink-launchpad được suy ra từ chủ đề và câu quy định của danh sách gốc, nên có thể chưa chính xác.

## Báo lỗi và đóng góp

Lỗi và đề xuất: mở issue trên GitHub. Lỗi bảo mật: xem [SECURITY.md](SECURITY.md), đừng mở issue công khai.

## Giấy phép

[Apache License 2.0](LICENSE). Xem thêm [NOTICE](NOTICE). Ứng dụng chứa mã của các tác giả khác theo giấy phép riêng của họ, ghi trong [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md). Giấy phép không cho quyền dùng tên và nhãn hiệu SEOAIO (mục 6 của Apache License 2.0).
