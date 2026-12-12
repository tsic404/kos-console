# 终端会话步骤、目标与审计

本页给出「终端」页的完整使用步骤和目标边界。最短示例见 [../README.md](../README.md)。

本页的打包投递、测试 Pod 与清理只用于隔离、干净、可复位的试用环境；包目录、系统组件或测试 Pod 已有同名对象时停止，不覆盖、不清理既有资源。

## 目标类型

| 目标 | 谁可以连接 | 说明 |
|---|---|---|
| 节点 | 全局 Owner | 部署必须声明节点执行身份与控制面凭据隔离；未声明时拒绝连接。首页不以节点 root 命令作示例。 |
| Pod 容器 | 按所属应用的写权限 | 未归属任何应用的 Pod 仅全局 Owner；Guest 看不到 Pod 目标。 |

目标以 `metadata.name` 与 `metadata.uid` 共同标识。同名替换会得到新 UID，旧会话不会继承它的授权。

## 前置检查

1. 组件 `Ready`，页面 `terminal` 出现在桌面。
2. 目标 Pod 所在命名空间已在安装时批准：

   ```sh
   kosadm install ... --application <namespace>
   ```

   未批准时页面读取或建立会话会返回 `terminal_target_source_unavailable`。

3. 控制面执行身份在目标命名空间拥有 `pods/exec`：

   ```sh
  kubectl auth can-i create pods --subresource=exec -n <namespace> \
    --as=system:serviceaccount:kos-system:kos-control-plane
   ```

   受测安装版本 `597cdca17988e9ae580f4bf52fc94d47c889273b` 在安装命名空间与已批准应用命名空间授予 `create pods` 的 `exec` 子资源，并绑定控制面 SA（`pkg/install/render.go`）。检查者需要 impersonate 该 ServiceAccount 的权限。若返回 no，先确认命名空间是否作为 `--application` 批准、安装版本是否包含该规则；不要直接把手工补 Role 当作标准步骤。

4. 测试 Pod 关闭 ServiceAccount 令牌自动挂载，且不挂载 Secret 或宿主路径：

   ```yaml
   spec:
     automountServiceAccountToken: false
   ```

   容器能读到控制面凭据或受保护存储值时，建立会话会以 `terminal_credential_boundary_unavailable` 拒绝。这是设计行为，应换一个干净 Pod，而不是绕过判定。

## 建立会话

从桌面「终端」页选择目标与容器，点击建立会话。页面会：

1. 调控制面创建会话，拿到一次性的会话令牌与执行身份；
2. 接入会话，状态从 `connecting` 变为 `connected`；
3. 只有 `connected` 状态接受输入。

等价的 API 步骤（运维复核用）：

```sh
# 1) 用账号会话令牌创建
curl -X POST http://<control-plane>/api/v1/terminal/sessions \
  -H "Authorization: Bearer <session-token>" \
  -H 'Content-Type: application/json' \
  -d '{"extension":"kos-console","targetType":"pod","targetId":"<pod>","targetUid":"<uid>","namespace":"<ns>","container":"<container>"}'

# 2) 用返回的终端令牌接入
curl -X POST http://<control-plane>/api/v1/terminal/sessions/<sessionId>/attach \
  -H "Authorization: Bearer <terminal-token>"

# 3) 输入一个批次（base64）
curl -X POST http://<control-plane>/api/v1/terminal/sessions/<sessionId>/input \
  -H "Authorization: Bearer <terminal-token>" \
  -H 'Content-Type: application/json' \
  -d '{"sequence":1,"data":"<base64>"}'
```

输入回执的 `output` 是该批次期间执行器收到的输出（base64）。同样的序号重放返回原回执，不会再次投递。

## 读审计

页面「会话审计」项读取控制面的会话事件，只展示获准读取的元数据：账号、扩展、会话、目标、容器、执行身份、事件类型、结果与时刻。它不记录原始输入、输出或令牌。

```sh
curl -H "Authorization: Bearer <session-token>" \
  http://<control-plane>/api/v1/pages/terminal
```

预期：按会话 ID 找到该会话分组，出现 `establish` 与 `end`；面板没有点击打开会话的控件，按分组核对。控制面确认会话结束后令牌失效，不能再输入。

## 结束与清理

结束会话时点击「断开」，只有页面显示「控制面已确认该会话结束」才算远端结束完成。本地「已结束」标签在断网时也会出现，不足以证明远端已结束；结束请求未获确认时页面报告「结果未知」或待确认，不要声称目标进程已停止。关闭页面不保证远端会话已确认结束。结束后按会话 ID 在「会话审计」核对本次会话。只清理本次创建的测试 Pod 与命名空间，不清理既有资源；不要把会话令牌写入脚本、日志或工单。
