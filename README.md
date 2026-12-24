# kos-console

KOS 系统应用：浏览器维护终端。它把控制面的终端会话面装成桌面里的「终端」页：在节点或 Pod 容器上建立会话、输入、断开，并读出会话审计；执行、凭据隔离与审计归控制面。

设计依据：`tsic/kos-design` 的 `kos-console/`（内部资料，需授权访问；本页的上手步骤不依赖它）。

## 前置

- 可用的 KOS 控制面与桌面（`kos-dashboard`）；组件由本页装载，已装载时从桌面打开「终端」开始。
- 目标 Pod 所在命名空间在安装时被批准（`kosadm install --application <ns>`）。控制面只在该命名空间拥有 Pod 读写；未批准的命名空间会返回“目标来源不可用”。
- 安装版本在安装命名空间与已批准应用命名空间（`--application`）授予控制面 `create pods` 的 `exec` 子资源：受测 `597cdca17988e9ae580f4bf52fc94d47c889273b` 在 `pkg/install/render.go` 写入该规则并绑定控制面 SA。更早的安装版本用 `kubectl auth can-i create pods --subresource=exec -n <namespace> --as=system:serviceaccount:kos-system:kos-control-plane` 核对；检查者需有 impersonate 权限。
- 测试 Pod 不挂载 ServiceAccount 令牌、Secret 或宿主路径（`automountServiceAccountToken: false`）。容器能读到控制面凭据或受保护存储值时，控制面按凭据边界拒绝连接；这是设计行为。
- 节点目标只属于全局 Owner，且部署必须声明节点隔离；Pod 目标按所属应用的写权限，未归属应用的 Pod 仅 Owner。
- 构建需要 Go 1.26 与 Node 22+。
- 打包投递、测试 Pod 与清理只用于隔离、干净、可复位的试用环境；包目录、系统组件或测试 Pod 已有同名对象时停止，不覆盖、不清理既有资源。

## 最短使用

```sh
make package
```

预期输出（归档与摘要，本版实测值）：

```text
dist/kos-console-0.1.0.tar.gz
sha256:220fe751f51b8d87693f0c0c70d7d2f5ad94dae23d5a8bb5ab88122095324c27
```

合入 `main` 或推送 `v*` 标签后，CI 的 `publish` 作业把同一包与 `.digest` 发布到 `ghcr.io/tsic404/kos-console`（标签 `main`、`sha-<提交短码>` 或标签名），可用 `oras pull ghcr.io/tsic404/kos-console:<tag>` 取回。

在隔离环境先确认包目录与系统组件没有同名制品；存在时停止，不要覆盖。然后把归档放进控制面节点的包目录，再按打印的摘要创建系统组件：

```yaml
apiVersion: kos.tsic.top/v1beta1
kind: SystemComponent
metadata:
  name: kos-console
spec:
  package:
    reference: kos-console-0.1.0.tar.gz
    digest: sha256:220fe751f51b8d87693f0c0c70d7d2f5ad94dae23d5a8bb5ab88122095324c27
```

组件 `phase: Ready` 后，从桌面打开「终端」，选择目标 Pod 与容器，建立会话，在容器里执行：

```sh
printf "kos-console-ok\n"
```

预期：页面显示 `kos-console-ok`。点击「断开」后，只有页面显示「控制面已确认该会话结束」才算远端结束确认；本地「已结束」标签在断网时也会出现，不足以证明远端已结束。按会话 ID 在「会话审计」核对建立与结束事件（不含原始输入、输出或令牌）。结束请求未确认时页面报告「结果未知」或待确认，不声称目标进程已停止；关闭页面不替代确认。完整步骤与目标边界见 [usage/terminal-session.md](usage/terminal-session.md)。

## 边界

- 浏览器不持有集群凭据；会话令牌只交付一次，审计只展示元数据。
- 只有 `connected` 状态接受输入；同一会话内输入序号递增，重复序号返回原接收结果。
- 节点会话仅全局 Owner，且要求部署声明 `root@node` 无法读取控制面凭据；首页不以节点 root 命令作示例。
- 本产品不实现终端传输、凭据保管或审计存储：执行通道与控制面凭据隔离由部署和 `kosd` 承担。

## 验证状态

- 受测基线：k3d + k3s v1.31.5；控制面 `kosd@66dcbc85`，安装 `kosadm@597cdca`；运行观察的扩展包来自基线 `c87a3b5a3e3f1bc044f6eb6265fafb28ca97d95d`，测试命名空间手工补 Role 仅作旁证；当前 head 只改 Markdown。
- 当前 head 打包：`make package` → `sha256:220fe751f51b8d87693f0c0c70d7d2f5ad94dae23d5a8bb5ab88122095324c27`，与基线内容同摘要。
- 已实测（基线运行，旁证）：页面读取、测试 Pod 会话、输入回执输出 `e6-console-ok`；结束确认与同 ID 审计的原始 JSON 未留存，只作旁证；未经过桌面渲染。
- 安装授权：正式前置是用 `--application` 批准测试命名空间后 `kubectl auth can-i create pods --subresource=exec -n <namespace> --as=system:serviceaccount:kos-system:kos-control-plane` 为 yes；手工 Role 仅作隔离旁证，不是标准安装必经步骤。测试 Pod 必须关闭 ServiceAccount 令牌自动挂载。
- 未验证：桌面浏览器中的实际渲染与桌面断开交互；控制面结束确认与同 ID 审计的原始 JSON 未留存。

## 文档

- 终端会话步骤、目标与审计：[usage/terminal-session.md](usage/terminal-session.md)
- 模块与资产：[reference.md](reference.md)
- 验收判据与用例归属：[verification/criteria.md](verification/criteria.md)
- 用户终点与证据形式：[verification/uat.md](verification/uat.md)
- 构建、测试与覆盖率：[development.md](development.md)

## 兼容旧入口

| 旧锚 | 新落点 |
|---|---|
| <a id="现有实现"></a>现有实现 | [reference.md#模块](reference.md#模块) |
