# SEOAIO Desktop

Ứng dụng giúp chủ website đặt link bằng tay. Ứng dụng chuẩn bị nội dung, mở đúng trang và ghi lại kết quả. Người dùng là người bấm gửi. Dữ liệu nằm trên máy của bạn; đăng nhập [SEOAIO](https://seoaio.org) là tuỳ chọn.

*English: a desktop app for website owners who place links by hand. It prepares the content, opens the right page and keeps track of the result; you press send. Your data stays on your computer; signing in to [SEOAIO](https://seoaio.org) is optional. Licensed under Apache-2.0.*

## Tải về

Bản mới nhất nằm ở trang [Releases](https://github.com/seoaio/seoaio-desktop/releases/latest):

| Hệ điều hành | File | Cần |
|---|---|---|
| macOS 13 trở lên, chip Intel hoặc Apple | `seoaio-desktop-macos.zip` | |
| Windows 10 hoặc 11, 64-bit | `seoaio-desktop-windows.zip` | WebView2 (có sẵn trên Windows 11) |
| Linux, x86-64 | `seoaio-desktop-linux.tar.gz` | `libwebkit2gtk-4.1`, GNOME Keyring hoặc Secret Service khác |

So mã kiểm tra với `SHA256SUMS.txt` trên cùng trang. Bản macOS được ký bằng Developer ID của CONNECT 358 COMPANY LIMITED và đã được Apple công chứng, nên mở được ngay. Bản Windows chưa được ký, nên lần đầu mở Windows sẽ hỏi lại: bấm **Thêm thông tin** rồi **Vẫn chạy**.

## Bốn phần

| Phần | Làm được gì |
|---|---|
| Đăng bài | Soạn một nội dung, viết phần mở đầu riêng cho từng website, cảnh báo khi các bài trùng nhau từ 80%. Website WordPress của bạn: tạo bài qua REST API sau khi xác nhận. Nơi khác: mở trang trong trình duyệt và copy tiêu đề, văn bản, HTML, link, tag. |
| Tìm cuộc trò chuyện | Soạn câu tìm kiếm cho Google, Bing, Reddit, Quora và diễn đàn, mở bằng trình duyệt. Lưu chủ đề kèm trạng thái và bản nháp câu trả lời. Ứng dụng không tự đọc kết quả tìm kiếm. |
| Directory | Danh sách 80 directory có sẵn, thêm của riêng bạn, nhập và xuất CSV. Mỗi website có hồ sơ để copy, mỗi directory có trạng thái, ngày và ghi chú. |
| Theo dõi link | Kiểm tra link còn không, dofollow hay nofollow. Vắng hai lần liên tiếp mới tính là mất. Trang bị lỗi thì giữ kết quả cũ. Khi đã đăng nhập SEOAIO, gửi link lên trang Backlink sau khi xem lại. |

## Đăng nhập SEOAIO

Không bắt buộc. Vào Cài đặt, nhập địa chỉ SEOAIO và bấm **Đăng nhập bằng trình duyệt**. Cách làm giống các ứng dụng desktop khác (OAuth cho ứng dụng cài trên máy, RFC 8252, có PKCE theo RFC 7636):

1. Ứng dụng mở một cổng trên `127.0.0.1`, chỉ trình duyệt trên máy này gọi được, và mở trang `/app/desktop` của SEOAIO.
2. Người dùng đăng nhập SEOAIO trên trình duyệt như thường, chọn không gian làm việc và bấm **Cho phép**.
3. Trình duyệt quay về `127.0.0.1` với mã dùng một lần (5 phút). Ứng dụng đổi mã cùng chuỗi bí mật nó giữ riêng để lấy khoá. Khoá nằm trong keychain, không nằm trong `seoaio.db`.

Khoá này làm việc **với đúng quyền của người đã đồng ý**: đọc website và thêm link đã đặt; không đăng bài, không quản lý thành viên, thanh toán hay API key. Đổi vai trò trên SEOAIO thì quyền của ứng dụng đổi theo; rời không gian làm việc hoặc bị khoá tài khoản thì khoá thôi dùng được. Mỗi người được tối đa 10 máy trong một không gian làm việc và có thể đăng xuất từng máy ở trang Nhà phát triển trên website.

Gửi link: trang Theo dõi link có nút **Gửi lên SEOAIO**. Ứng dụng đọc danh sách website trên SEOAIO, xếp mỗi link vào website nó trỏ về và cho xem trước. Bấm gửi mới thêm vào trang Backlink; link SEOAIO đã có thì bỏ qua.

Bản phát hành có thể đặt sẵn địa chỉ SEOAIO khi build: `wails build -ldflags "-X seoaio/desktop/internal/seoaio.DefaultServer=https://..."`. Khi tự chạy SEOAIO trên máy (`http://localhost:3000`), đánh dấu ô *SEOAIO chạy trên máy này hoặc trong mạng nội bộ*.

## Quy tắc không được phá

1. **Không tự gửi gì.** `internal/confirm` phát mã dùng một lần cho đúng nội dung và nơi nhận đã xem, có hạn 15 phút. Chỉ hai chỗ ghi ra ngoài: `wordpress.Send` cho một bài, và `seoaio.Client.AddLinks` cho một lô link đã xem; cả hai chỉ chạy khi có xác nhận đó. Bài, website, tài khoản, tag hay danh sách link thay đổi thì phải xem lại từ đầu. Ngoài ra chỉ có đăng nhập và đăng xuất SEOAIO, khi người dùng bấm.
2. **Không có** lịch gửi, nút gửi hàng loạt, giải captcha, tự điền biểu mẫu hay tạo tài khoản.
3. **Dữ liệu chỉ ở máy người dùng.** Ứng dụng chỉ gọi website WordPress của họ, các trang trong phần Theo dõi link, và SEOAIO khi người dùng đăng nhập, gửi link hoặc đăng xuất. Không có thống kê sử dụng.
4. **Không gọi địa chỉ nội bộ**, trừ website mà người dùng đã đánh dấu là chạy trên máy hoặc mạng nội bộ.

`internal/rules` đọc mã nguồn để kiểm tra các quy tắc này, ví dụ chỉ `wordpress.go` và `seoaio/api.go` được dùng `POST`, chỉ `seoaio/signin.go` được mở cổng nghe, và không file nào dùng bộ hẹn giờ. `TestWhatTheInterfaceCanCall` liệt kê mọi hàm giao diện gọi được. Nếu một test ở đây hỏng, hãy sửa mã chứ đừng nới test.

## Dữ liệu nằm ở đâu

| Hệ điều hành | Thư mục chứa `seoaio.db` |
|---|---|
| macOS | `~/Library/Application Support/SEOAIO` |
| Windows | `%AppData%\SEOAIO` |
| Linux | `~/.config/SEOAIO` |

Mật khẩu ứng dụng WordPress và khoá SEOAIO nằm trong keychain của hệ điều hành, tên dịch vụ `SEOAIO Desktop`. Trên Linux cần một dịch vụ Secret Service như GNOME Keyring; nếu không có, ứng dụng báo lỗi và không lưu mật khẩu ở chỗ khác.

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
3. GitHub Actions (`.github/workflows/release.yml`) build bản Windows và Linux, đặt sẵn địa chỉ `https://seoaio.org`, rồi đăng lên Releases kèm `SHA256SUMS.txt`.
4. Bản macOS được build trên máy Mac có Developer ID (`./release.sh` với các biến ký ở dưới), rồi đưa lên cùng bản phát hành. Sau đó `SHA256SUMS.txt` được tính lại từ mọi gói trên bản phát hành.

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

Test Go không cần build giao diện trước, vì `frontend/dist/.keep` được giữ trong repo. Test dùng WordPress giả, trang web giả, keychain giả và database tạm.

## Cấu trúc

```
main.go              cửa sổ Wails
internal/bridge      các hàm giao diện được gọi
internal/confirm     mã xác nhận dùng một lần
internal/guard       HTTP client duy nhất, chặn địa chỉ nội bộ
internal/wordpress   REST API của WordPress
internal/seoaio      đăng nhập SEOAIO qua trình duyệt và gửi link đã xem
internal/post, talk, directory, link, website, settings
internal/store       SQLite và migration
internal/secret      keychain
internal/rules       test đọc mã nguồn để giữ các quy tắc
frontend/src         React; mọi câu chữ nằm trong messages/vi.json và en.json
scripts              đóng gói bản phát hành, ghi giấy phép của thư viện
```

Danh sách directory nằm trong `internal/directory/directories.json`. Trước khi thêm một mục, mở địa chỉ để chắc chắn đó đúng là directory ấy và ghi ngày vào `checked`.

## Giới hạn

- Bản Windows chưa được ký bằng chứng thư của nhà phát triển, nên Windows cảnh báo khi mở lần đầu. Bản macOS tự build mà không đặt `SEOAIO_SIGN_IDENTITY` chỉ có chữ ký tạm (ad-hoc), và macOS cũng sẽ cảnh báo.
- Bản Windows và Linux được build trên GitHub Actions nhưng chưa được chạy thử trên máy thật.
- Ứng dụng không tự cập nhật.
- Link do JavaScript tạo ra sau khi tải trang không được nhìn thấy.
- Trang trả về 404 hoặc 410 tính là một lần vắng link.
- Bài viết chưa bấm Lưu sẽ mất khi đóng cửa sổ.
- Địa chỉ directory được kiểm tra ngày 21/12/2026. Các trang từ chối truy cập tự động (Product Hunt, G2, Capterra, AlternativeTo) không có trong danh sách; hãy tự thêm nếu cần.

## Báo lỗi và đóng góp

Lỗi và đề xuất: mở issue trên GitHub. Lỗi bảo mật: xem [SECURITY.md](SECURITY.md), đừng mở issue công khai.

## Giấy phép

[Apache License 2.0](LICENSE). Xem thêm [NOTICE](NOTICE). Ứng dụng chứa mã của các tác giả khác theo giấy phép riêng của họ, ghi trong [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md). Giấy phép không cho quyền dùng tên và nhãn hiệu SEOAIO (mục 6 của Apache License 2.0).
