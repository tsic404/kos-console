# 用户终点与证据形式

本页列出终端页的用户终点和可核验的证据形式。执行环境、结果与日期留在对应 PR/任务，不写进本页。

## 环境

- 隔离、可复位的 KOS 集群；控制面与桌面已装载；终端组件 `Ready`。
- 一个自建、无敏感数据、无 ServiceAccount 令牌、无 Secret 与宿主路径的测试 Pod。
- 测试 Pod 所在命名空间已作为 `--application` 批准，并核对控制面执行身份在目标命名空间的 exec 子资源授权：`kubectl auth can-i create pods --subresource=exec -n <namespace> --as=system:serviceaccount:kos-system:kos-control-plane` 为 yes；检查者需有 impersonate 权限。若为 no，先修正安装批准或版本；手工补 Role 只作已披露的隔离旁证，不是正式前置。
- 不使用节点 root 命令、生产凭据或真实用户数据；证据脱敏。

## 场景

### UAT-CONSOLE-1 在测试 Pod 中执行无害命令

1. 从桌面打开「终端」，选择测试 Pod 与容器。
2. 建立会话，确认状态为 `connected`。
3. 执行 `printf "kos-console-ok\n"`。

预期：页面显示 `kos-console-ok`；执行身份显示为 `container:<namespace>/<pod>/<container>`；输入回执带该输出。

证据：页面截图、会话创建与输入回执（令牌打码）、测试 Pod 的命名空间/UID。

### UAT-CONSOLE-2 控制面确认结束并读到审计

1. 点击「断开」，等待页面显示「控制面已确认该会话结束」。
2. 若页面只显示本地「已结束」、报告「结果未知」或待确认，记录该结果，不声称远端已结束或目标进程已停止。
3. 按会话 ID 在「会话审计」找到本次会话分组。

预期：页面出现「控制面已确认该会话结束」后，审计出现 `establish` 与 `end` 事件；事件只含账号、扩展、会话、目标、容器、执行身份、类型、结果与时刻，不含原始输入、输出或令牌；确认结束后再用该令牌输入被拒绝。本地「已结束」标签、关闭页面或结果未知都不能替代控制面确认。

证据：显示「控制面已确认该会话结束」的页面截图、审计页面 JSON 或截图、结束请求响应；结果为未知时同样保留提示。

### UAT-CONSOLE-3 目标与凭据边界

1. 用未批准命名空间的 Pod 建立会话。
2. 用挂载了 ServiceAccount 令牌或 Secret 的 Pod 建立会话。

预期：前者返回 `terminal_target_source_unavailable`；后者返回 `terminal_credential_boundary_unavailable`。两者都不会建立可输入的会话。

证据：两次拒绝响应与页面提示；说明使用的是隔离测试 Pod。

## 清理

只删除本次创建的测试会话、测试 Pod 与命名空间；已有同名资源不覆盖、不复用作清理对象；丢弃或复位隔离集群。不保留测试令牌与凭据。
