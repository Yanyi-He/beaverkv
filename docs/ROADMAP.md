# BeaverKV：从骨架到手写 Raft

本项目的重点是你亲手把论文规则翻译成可验证的代码。v0.1 只完成外围框架，不提前替你写完
Election、Replication、Commit、Persistence。建议每个里程碑单独开分支、写测试、提交 PR。

算法基线：[Raft 原论文 Figure 2、§5–7](https://raft.github.io/raft.pdf)。
客户端交互与重试可参考 [Ongaro 博士论文 §6.3](https://github.com/ongardie/dissertation/blob/master/online.pdf)。
先能解释规则为什么存在，再开始写对应的实现。

## M0：可运行骨架（v0.1，已完成）

- [x] Go module、目录边界、HTTP proposer 接口和 CLI / Go SDK。
- [x] 内存 KV、Put / Get / Delete / 版本 CAS。
- [x] 确定性 Apply、顺序检查、最近请求去重、冲突与过期 ID 拒绝。
- [x] 并发 CAS、重复请求、失败 CAS 重试、删除重建和重放测试。
- [x] Makefile、单机 Docker / Compose、CI 配置和能力标识。
- [x] Raft / WAL / RPC / Snapshot 类型与显式错误桩。

验收：`make check`；本地启动后完成四种操作；`/healthz` 明确返回 `raft=false`、`durable=false`。
这一阶段只能证明单进程行为，不证明分布式正确性。

## M1：选主和可控测试环境（下一步）

入口：`internal/raft/election.go`、`state.go`、`transport.go`。

1. 注入时钟和随机源，搭建可推进时间的 fake clock；不要让单测依赖随意的 `Sleep`。
2. 实现能丢弃、复制、延迟、重排消息和隔离指定链路的内存 Transport。
3. 逐条实现 Figure 2 的 follower / candidate / leader 转换、随机选举超时、心跳。
4. 实现 RequestVote 的 term 比较、每任期最多一票、日志新旧比较和高任期退位。

验收：同任期最多一个 leader；正常连通的 3 节点最终选出 leader；隔离旧 leader 后能重新选主；
日志更旧的 candidate 拿不到本不该得到的票；记录测试随机种子和消息历史。

这里可先用可观察的内存存储替身，但不能因此宣称支持重启安全。真正授票前的持久化由 M2 落实。
已有 `TestScaffoldFailsExplicitly` 是桩的边界检查；实现对应方法时，用真实行为测试替换相关断言。

## M2：WAL 与崩溃恢复

入口：`internal/storage/wal.go`、`recovery.go`。

1. 先写磁盘格式说明：版本、长度、checksum、批次边界、尾部截断策略。
2. 定义 `Save` 的原子恢复语义：HardState 与日志 suffix 的更新不能恢复出相互矛盾的组合。
3. 实现 append / fsync / Load，拒绝两个进程同时占用同一个数据目录。
4. 把 term / votedFor / 日志写入接入 Raft，在对外确认前完成持久化。

验收：先授票再崩溃，重启后同任期不能再投另一人；已确认日志不会因重启消失；
部分写入的尾部按明确策略处理；非尾部 checksum 损坏可见地失败。
不要把恢复出的最后一条日志直接当成已提交日志。

## M3：日志复制与冲突修复

入口：`internal/raft/replication.go`、`transport.go`、`proto/raft.proto`。

1. 实现 AppendEntries 前缀匹配和冲突 suffix 替换；已提交日志永远不能被截断。
2. leader 为每个 peer 维护 nextIndex / matchIndex；拒绝响应后回退并重试。
3. 正确处理重复、延迟、乱序 RPC 和旧任期响应，先跑 fake network。
4. 选择并锁定 protobuf 编译器 / Go 生成器版本，再接入真实进程间 RPC。

验收：落后的 follower 追平；旧 leader 的未提交 suffix 在分区恢复后被修复；
重复请求不会破坏日志；收到更高 term 后立即退位；成功应答前日志已经落盘。

## M4：提交、状态机和日志化读取

入口：`internal/raft/commit.go`、`replication.go`、`internal/statemachine/`。

1. 实现当前任期提交规则，不能只凭旧任期日志获得多数副本就直接提交该 index。
2. 实现独立 apply loop、no-op 的 index 推进，以及 proposal → apply result 的等待机制。
3. 接入现有确定性 KV；GET 也先走日志，不开放本地 follower 读取捷径。
4. 处理 leader 变更、超时和未知结果；客户端沿用同一身份和 payload 重试。
5. 新增真正 3 进程、独立数据目录的部署，以及 `SIGKILL` / 重启故障脚本。

验收：少数派无法确认新写入或新读取；已返回成功的写入在 leader 宕机后仍能读到；
失败 CAS 的重试不会在后续状态变化时意外成功；读写历史能通过顺序 KV 模型的线性一致性检查。
通过这些检查之后，再把 README 和健康状态中的 Raft / 持久化能力改为已实现。

## M5：Snapshot 与日志压缩

入口：`internal/raft/snapshot.go`、`internal/storage/recovery.go`。

快照必须包含 KV、版本、client sessions、lastApplied 和 index/term 元数据。
实现原子保存、InstallSnapshot、重启恢复、保留兼容 suffix 的规则。快照可靠落盘前不能删日志前缀。

验收：极度落后的 follower 通过快照恢复后继续追赶；快照后重启不重复执行已完成请求；
删除重建后的旧版本 CAS 仍失败；损坏 / 中断的快照安装不能覆盖一个可恢复的有效状态。

## M6：可观测性、演示与实验接入

- `operator/`：真实节点状态、leader 定位、进程管理；成员集合仍固定。
- `visualizer/`：先做明确标记的教学模拟器，再连接真实节点；真实视图展示 term、role、
  commitIndex、lastApplied、nextIndex / matchIndex，不按在线数量伪造提交能力。
- `docs/COAN.md`：实验配置和非关键控制面适配，明确降级策略。
- 后续单独设计 Watch、Lease、Fencing Token、ReadIndex、认证和动态成员变更。

线上用户数据仍交给成熟数据库。不要为了展示 Raft，给 Kafka 消费组已经协调的任务再套一层锁。
