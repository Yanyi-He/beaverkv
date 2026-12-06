# BeaverKV 实现进度与验收边界

v0.2 已从内存骨架推进到可运行的固定成员 Raft 集群。核心为手写实现，未引入现成 Raft 库。
这里的“完成”指代码、部署路径和对应自动测试已经落地，不等同于经过长期生产验证。

| 阶段 | 已实现 | 主要验收 |
| --- | --- | --- |
| M0：KV 边界 | API、CLI、Go SDK、版本 CAS、请求去重 | 生命周期、并发 CAS、重试和顺序检查 |
| M1：选主 | 随机超时、持久化投票、日志新旧检查、高任期退位、check-quorum | 注入时钟、分区选主、重启后不重复投票 |
| M2：持久化 | 帧格式、双校验和、fsync、目录锁、身份绑定、恢复提交边界 | 冲突 suffix、截断尾帧、损坏失败、磁盘错误停止服务 |
| M3：复制 | AppendEntries、nextIndex/matchIndex、冲突修复、真实 HTTP RPC | 少数派不能确认、旧消息不截断日志、已提交前缀不覆盖 |
| M4：提交和读取 | 当前任期多数派提交、no-op、顺序 apply、日志化 GET、SDK 重试 | 真实 TLS 三进程强杀、重选、全量重启、有限并发历史检查 |
| M5：快照 | 原子 checkpoint、压缩、InstallSnapshot、版本和 session 恢复 | 落后进程追赶、失败 CAS 重试语义、备份恢复到新集群 |
| M6：运维 | 状态、就绪、指标、只读实时页面、TLS、operator、三容器部署 | 浏览器状态测试、证书/令牌拒绝、Docker 卷恢复 |

## 本地验收

```sh
make check
python3 scripts/docker_smoke.py
cd visualizer && npm ci && npx playwright install chromium && npm test
```

状态页使用实际 RPC 采样，不按在线节点数量伪造写入能力。少数派上的新 GET 也不能绕过共识。
备份通过新的多数派屏障后生成，恢复必须使用新 cluster ID 和空数据目录。

## 上线前仍需完成的工作

参见 [PRODUCTION.md](PRODUCTION.md)：独立协议审查、更长的随机故障和断电测试、目标硬件容量测试、
备份恢复演练、告警和证书轮换演练、实际环境 SLO。现有有限历史检查不是完整线性一致性证明。

当前要求固定、受控的长生命周期 client ID。会话不会静默删除，默认最多 10,000 个；
CLI 默认随机 ID 适合临时操作，常驻服务必须复用身份并维护递增 request ID。
面向任意数量短客户端之前，需要单独设计可验证的注册、过期和拒绝旧身份的协议。

## 后续独立功能

Watch、Lease/Fencing、ReadIndex、动态成员变更、RBAC、预投票、批量持久化和快照分块不在本版中。
这些能力需要自己的协议和故障验收，不能仅增加几个 API 就标记完成。

COAN 接入仅提供 [适配示例和约束](COAN.md)，未修改线上 COAN 或替换其成熟数据库。

算法依据：[Raft 原论文](https://raft.github.io/raft.pdf)；
[客户端交互和快照说明](https://github.com/ongardie/dissertation/blob/master/online.pdf)。
