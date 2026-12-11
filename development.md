# 构建、测试与覆盖率

本页保留开发入口。安装与使用见 [README.md](README.md)、[usage/terminal-session.md](usage/terminal-session.md)。

## 命令

```sh
make build    # go build ./...
make package  # 生成扩展包与摘要到 dist/
make lint     # gofmt + go vet + 全部脚本语法检查
make test     # Go 单测 + 浏览器侧单测
make cover    # 同一套单测的覆盖率门禁：Go 语句与 JS 行均 ≥80%
```

## 源码布局

| 路径 | 内容 |
|---|---|
| `app/` | 扩展声明、页面注册、目标读取与页面条目 |
| `terminal/` | 控制面会话客户端与令牌状态机 |
| `assets/` | 终端页面文档与浏览器资产 |
| `cmd/package/`、`internal/artifact/` | 打包入口与摘要自验 |
| `tests/shell/` | 浏览器资产单测 |
| `tests/fixtures/` | 单测替身（不计覆盖） |

## 覆盖率

`make cover` 同时跑 Go 与 JS 两套单测，任一低于 `COVERAGE_MIN`（默认 80）即失败。Go 按 `coverage.out` 的语句块计数，块在多个测试二进制重复出现时取最大计数；JS 从 LCOV 统计每个随包脚本的行覆盖，`scripts/js-coverage.mjs` 会核对报告与实际随包文件集合：报告多出未随包文件、或随包文件缺记录都失败。`tests/shell/production_modules.test.js` 加载全部随包脚本，因此未测脚本以 `0/N` 留在分母。
