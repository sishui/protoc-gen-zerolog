# protoc-gen-zerolog

`protoc` 插件，为 Protobuf 消息生成 [zerolog](https://github.com/rs/zerolog) 的 `MarshalZerologObject` 方法，使消息可以直接作为结构化日志字段输出。

生成代码支持标量、枚举、嵌套消息、`oneof`、`repeated`、`map` 及常用 Well-Known Types，并支持 `debug_redact` 脱敏。

## 安装

```bash
go install github.com/sishui/protoc-gen-zerolog/cmd/protoc-gen-zerolog@latest
```

也可以从 [Releases](https://github.com/sishui/protoc-gen-zerolog/releases) 下载对应平台的二进制文件。

确保 `protoc-gen-zerolog` 所在目录（通常是 `$(go env GOPATH)/bin`）已加入 `PATH`，然后验证：

```bash
protoc-gen-zerolog --version
```

生成代码依赖 `zerolog`：

```bash
go get github.com/rs/zerolog
```

## 使用

### 1. 在 `.proto` 中标记敏感字段（可选）

```proto
message User {
  string name = 1;
  string password = 2 [debug_redact = true];
}
```

开启脱敏（默认）时，`password` 在日志中输出为 `"[REDACTED]"`。

### 2. 生成代码

与 `protoc-gen-go` 一起生成 `.pb.go` 和 `.pb.zerolog.go`。

使用 [buf](https://buf.build/)（参考 [`example/buf.gen.yaml`](example/buf.gen.yaml)）：

```yaml
version: v2
plugins:
  - remote: buf.build/protocolbuffers/go:v1.36.1
    out: gen
    opt: paths=source_relative
  - local: protoc-gen-zerolog
    out: gen
    opt:
      - paths=source_relative
      - omitzero=false
      - debug_redact=true
      - skip_deprecated=false
```

```bash
buf generate
```

或直接使用 `protoc`：

```bash
protoc -I . \
  --go_out=. --go_opt=paths=source_relative \
  --zerolog_out=. --zerolog_opt=paths=source_relative,omitzero=false,debug_redact=true,skip_deprecated=false \
  your.proto
```

### 3. 在 Go 代码中输出日志

```go
import "github.com/rs/zerolog/log"

log.Info().Object("user", user).Send()
```

输出示例：

```json
{"level":"info","user":{"name":"alice","password":"[REDACTED]"},"time":"2026-12-23T11:20:00+08:00"}
```

## 插件选项

| 选项              | 默认值   | 说明                                                                                    |
|-------------------|----------|-----------------------------------------------------------------------------------------|
| `paths`           | `import` | `protogen` 标准选项，常用 `paths=source_relative`                                       |
| `omitzero`        | `false`  | 为 `true` 时只输出非零值字段（具有显式 presence 的字段除外）                            |
| `debug_redact`    | `true`   | 为 `true` 时将 `[debug_redact = true]` 字段输出为 `"[REDACTED]"`；为 `false` 时输出原值 |
| `skip_deprecated` | `false`  | 为 `true` 时跳过 `[deprecated = true]` 字段                                             |

## 示例

完整示例见 [`example/`](example/)：

```bash
cd example
buf generate
go run .
```
