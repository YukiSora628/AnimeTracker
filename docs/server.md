# Linux 服务器版

服务器版会定时检查订阅、交给本机 qBittorrent 下载，并将适合浏览器播放的 MP4 上传到私有 OSS。它使用独立的 SQLite 数据库和密钥。不要直接复制 Windows 版使用 DPAPI 加密的数据库。

## 构建

在项目根目录准备 Go 1.25+、Node.js 22.12+ 和 npm。先构建前端，Go 会把 `web/dist` 嵌入可执行文件。

~~~sh
(cd web && npm ci && npm run build)
CGO_ENABLED=0 go test -count=1 ./...
CGO_ENABLED=0 go vet ./...
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o animetracker ./cmd/server
~~~

Windows 上也可运行 `.\build.ps1 -Target Server`，产物为 `release/animetracker`。交叉编译只检查 Linux 代码并生成程序，Linux 测试需在 Linux 上运行。

## 运行前准备

- 使用普通服务账号和进程管理器运行程序。准备 FFmpeg、ffprobe、libx264、libass 和中文字体。确保程序可以写入状态目录，并与下载器共享同一个下载目录。默认路径与本机监听端口见 [Linux 入口](../cmd/server/main_linux.go)。
- 单独运行一个仅本机可访问的 qB Web UI，保持认证开启。根据入口中的账号和端口设置服务。通过进程环境传入 `TRACKER_QB_PASSWORD`。
- 将至少 20 个字符的随机网页口令通过 systemd 的 `LoadCredential` 注入为 `login`。程序从 `CREDENTIALS_DIRECTORY` 读取该文件。不要把口令、服务器配置或 SSH 私钥放进仓库。
- 设置 `OSS_REGION` 和 `OSS_BUCKET`。同地域内网端点可用时设置 `OSS_INTERNAL=true`。优先通过 `OSS_USE_ROLE=true` 使用 ECS 实例角色，也可从服务环境读取 `OSS_ACCESS_KEY_ID` 和 `OSS_ACCESS_KEY_SECRET`。只授予所需对象前缀的读写、分片上传和元数据权限。
- 通过 SSH 将网页端口转发到本机相同端口，用 `127.0.0.1` 访问。程序会校验 Host 和 Origin。管理界面及 qB Web UI 都应保持本地监听。

## 存储与播放

**开启前请确认接受自动清理。** 服务器只将网页播放用的 MP4 存入 OSS。转换可能只保留首条音轨并烧录一条受支持的内嵌文本字幕，外挂字幕和其他附件没有单独的云端副本。若需保存原始文件或持续做种，请先另行备份。

- 上传后校验对象大小、CRC64 和视频文件头，保存可播放状态。删除前会再次检查云端内容，并核对本程序新建的 qB 任务、标签、路径和文件信息。确认后由 qB 删除该任务及下载文件。共用路径、多视频任务或信息不匹配时保留文件。
- 上传失败后可手动重试，后台也会在 30 分钟后重试。网络异常的清理任务约 5 分钟后复核。下载目录剩余空间不足 4 GiB 时暂缓新提交和转换，仍须为正在下载的文件及转码留出空间。
- 网页播放器经服务端按需读取私有对象，支持拖动进度并按集记录观看。移除订阅不会删除 OSS 对象。
- 升级前停服并安全备份状态目录。恢复时需同时保留数据库和配套的 `vault.key`。下载器会话、OSS 对象和部署凭据应分别备份。

## 测试边界

默认测试使用临时目录和模拟下载器。真实 OSS 和 qB 集成测试仅在显式设置 `TRACKER_OSS_TEST=1` 或 `TRACKER_CLEANUP_TEST=1` 时运行，会写入测试对象。清理测试还要求专用的 `TRACKER_TEST_DOWNLOADS`、`TRACKER_TEST_QB_ADDRESS`、`TRACKER_TEST_QB_USER`、`TRACKER_TEST_QB_PASSWORD`，会创建和删除合成视频任务。请使用隔离的测试账号、目录及存储空间。
