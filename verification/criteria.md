# 验收判据与用例归属

本页保留终端页的验收判据和用例落点。执行记录与证据留在对应 PR/任务，不写进本页。

## 判据

| 判据 | 可观察结果 | 用例落点 |
|---|---|---|
| 声明与页面 | 声明是合法扩展清单；只贡献 `terminal` 页与空闲设置；卸载只撤下自己 | `app/declaration_test.go`、`app/terminal_page_test.go` |
| 页面条目与动作 | 五个条目按顺序各有自己的来源；恰好一个创建动作与一个结束动作 | `app/terminal_page_test.go` |
| 目标类型 | 节点目标仅 Owner；Pod 目标按账号权限给出可用性 | `app/readings_test.go` |
| 节点目标 | Owner 看到节点与 `root@node` 执行身份；非 Owner 不读来源 | `app/target_inventory_test.go` |
| Pod 目标 | Member 看到自己有写权限的应用 Pod；Owner 看到全部；Guest 看不到；暂停应用不贡献 Pod | `app/readings_test.go`、`app/target_inventory_test.go` |
| 会话视图 | 会话 JSON 不含令牌、原始输入或输出 | `app/session_projection_test.go` |
| 页面读取失败 | 来源缺失、读取失败、审计不可用各有稳定失败码，不以空数据冒充成功 | `app/page_read_failures_test.go` |
| 会话状态机 | 仅 `connected` 接受输入；序号递增；重复序号返回原回执；结束/断网/空闲后不再输入 | `terminal/session_test.go`、`terminal/session_failures_test.go`、`tests/shell/session.test.js` |
| 输入回执 | 回执带执行器在该批次期间产生的输出 | `terminal/session_failures_test.go` |
| 审计读取 | 审计从给定游标继续，只含元数据与结果 | `terminal/client_surface_test.go`、`tests/shell/api.test.js` |
| 客户端面 | 只暴露终端会话面，不暴露其他控制面路由 | `terminal/client_surface_test.go` |
| 打包 | 归档与摘要写出；资产顺序不变时摘要不变，资产变化时摘要变化；拒绝越界资产 | `cmd/package/run_test.go`、`internal/artifact/artifact_test.go` |
| 浏览器资产全集 | `production_modules.test.js` 加载 `assets/` 下全部脚本，未测脚本仍计入行覆盖分母 | `tests/shell/production_modules.test.js` |

## 用例边界

- `tests/shell/` 用 Node 测试运行器加载浏览器模块，用脚本化控制面替身驱动；`tests/fixtures/` 不进覆盖分母。
- Go 单测覆盖声明、页面读取、目标清单、会话状态机、客户端与打包；不启动真实控制面。
- 页面数据面的断言不等于桌面渲染；真实填写 `pods/exec` 与凭据边界由独立运行验收覆盖。
