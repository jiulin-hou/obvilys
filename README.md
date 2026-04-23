# Obvilys

自托管的零知识加密工具，支持加密文件分享和端对端加密聊天室。所有加密均在浏览器内完成，服务器无法读取文件内容或聊天消息。

## 功能

- **加密文件传输** — AES-256-GCM 加密，支持有效期、下载次数限制、访问密码
- **加密聊天室** — 端对端加密，支持多人、文件传输、房主宽限期
- **零知识** — 加密密钥仅存在于分享链接的 `#` 片段中，服务器永远不可见
- **自托管** — 单二进制文件，零外部依赖

## 下载

前往 [Releases](../../releases) 页面，根据你的系统下载对应压缩包：

| 平台 | 文件 |
|------|------|
| Windows (64位) | `obvilys-*-windows-amd64.zip` |
| Windows (ARM) | `obvilys-*-windows-arm64.zip` |
| macOS (Intel) | `obvilys-*-darwin-amd64.tar.gz` |
| macOS (Apple Silicon) | `obvilys-*-darwin-arm64.tar.gz` |
| Linux (64位) | `obvilys-*-linux-amd64.tar.gz` |
| Linux (ARM) | `obvilys-*-linux-arm64.tar.gz` |

解压后得到可执行文件和示例配置，按下方步骤启动即可。

## 快速启动

### 1. 配置

复制示例配置并按需修改：

### 2. 配置

复制示例配置并按需修改：

```bash
cp obvilys.example.toml obvilys.toml
```

最简配置（纯 HTTP，本地测试用）：

```toml
[server]
host = "0.0.0.0"
port = 8080
base_url = "http://localhost:8080"

[storage]
path = "./data/files"
```

启用 HTTPS（推荐，Web Crypto API 需要安全上下文）：

```toml
[server]
host = "0.0.0.0"
port = 8443
base_url = "https://your-domain.com:8443"

[server.tls]
auto_cert = true   # 自动生成自签名证书
```

### 3. 运行

```bash
# Linux / macOS
./obvilys -config obvilys.toml

# Windows
obvilys.exe -config obvilys.toml
```

浏览器访问 `http://localhost:8080`（或 `https://localhost:8443`）即可使用。

> 使用自签名证书时浏览器会提示安全警告，点击"继续访问"即可。

## 从源码构建

需要 Go 1.22+：

```bash
git clone <repo-url>
cd obvilys
go build -o obvilys .
```

## 配置说明

| 配置项 | 说明 | 默认值 |
|--------|------|--------|
| `server.host` | 监听地址 | `0.0.0.0` |
| `server.port` | 监听端口 | `8080` |
| `server.base_url` | 对外访问地址（用于生成分享链接） | `http://localhost:8080` |
| `server.tls.auto_cert` | 自动生成自签名证书 | `false` |
| `server.tls.cert_file` | 自定义证书路径 | — |
| `server.tls.key_file` | 自定义私钥路径 | — |
| `storage.path` | 文件存储目录 | `./data/files` |
| `limits.max_file_size` | 单文件大小上限 | `2GB` |
| `limits.max_expiry` | 最长有效期 | `7d` |
| `admin.token` | 管理 API 令牌（留空则禁用） | — |

## 安全说明

- 加密密钥通过 URL `#fragment` 传输，不发送至服务器
- 文件加密使用 AES-256-GCM，密钥由 `crypto.getRandomValues()` 生成
- 有密码的聊天室使用 PBKDF2 从密码派生密钥
- 管理员 API 使用 Bearer Token 保护

## License

[GNU Affero General Public License v3.0](LICENSE)
