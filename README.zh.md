<p align="center">
  <img src="static/logo.svg" alt="Atlas" width="64" height="64" />
</p>

<h1 align="center">Atlas</h1>
<p align="center">
<p align="center"><a href="https://github.com/cuihairu/atlas/releases"><img src="https://img.shields.io/github/v/release/cuihairu/atlas" alt="Release" /></a> <a href="https://cuihairu.github.io/atlas/zh/"><img src="https://img.shields.io/badge/%E6%96%87%E6%A1%A3-blue" alt="文档"></a> <a href="./LICENSE"><img src="https://img.shields.io/badge/License-Apache_2.0-blue.svg" alt="License: Apache-2.0" /></a> <a href="https://codecov.io/gh/cuihairu/atlas"><img src="https://img.shields.io/codecov/c/github/cuihairu/atlas" alt="Codecov" /></a></p>
</p>
<p align="center">
  <strong>Atlas — Game Infrastructure Directory / Control Plane for Online Games</strong><br/>
  <em>Atlas：面向在线游戏的服务器注册、发现与角色目录基础设施 —— 服务器注册、发现、角色目录、接入推荐、生命周期与运维协调。</em>
</p>

<p align="center">
  Atlas is a lightweight control plane for online games, providing game server registration, discovery, health tracking, and account-to-character directory services.<br/>
  技术底座：Go 1.27，REST（net/http）与 gRPC 双传输，存储接 PostgreSQL（pgx/v5）/ Redis（go-redis）（MySQL 实现已备、主程序装配未接，运行时 `ATLAS_STORE` 目前仅 memory/postgres），指标用 Prometheus client，事件总线适配 Kafka / NATS / RabbitMQ 客户端——全部基于开源组件构建，仓库自身以 Apache-2.0 发布。
</p>

[English](README.md) | [中文](README.zh.md)

---

## 演示站点

**演示站点 https://atlas.cuihairu.site/ ｜ 演示账号 `demo` / `demo-ab36cfc2cb77ac66ccd0523512efffbe`（体验用，数据为模拟且可弃置）**

- 演示账号为 viewer 只读角色（沙箱账号，不能改动任何数据）；管理员密钥只在部署机上，不对外。
- 站点由 CI 从 main 分支部署（主分支测试全绿才上线，失败自动回滚）；演示数据为模拟、可弃置，部署栈与数据生命周期由部署机管理。
- 站内跑着演示舰队模拟器：一组模拟游戏服持续注册、心跳、写入角色与跨服配置数据。

---

## 定位

Atlas 是游戏后端的 **Game Infrastructure Directory**，围绕四个问题构建：

| 模块 | 回答的问题 | 说明 |
| --- | --- | --- |
| **Registry** | "我是谁？" | 游戏服务器上线时注册自身身份、拓扑位置与接入端点 |
| **Discovery** | "谁在线？" | 客户端与工具查询可用服务器，含健康状态与负载 |
| **Directory** | "我的角色在哪？" | 账号 → 角色的跨服索引，让玩家看到自己的全部角色 |
| **Routing** | "我应该去哪个服务器？" | 基于区域、版本、容量、负载推荐接入目标 |

> **Atlas 是独立服务，网关层可选。**
>
> Atlas 可以独立运行。APISIX、Kong、Envoy、Nginx 都可以作为接入层，负责 TLS、认证、限流、WAF 与可观测性。Atlas 推荐 APISIX（动态路由 + 限流插件 + 国内社区），但不限制网关选型。

### 边界声明（Control Plane，2026-10-04 定稿）

> **Atlas is a game infrastructure control plane, not a game backend.**
>
> Atlas 回答**目录性问题**："我是谁？""谁在线？""我的角色在哪？""该进哪台服？"
> 永远不回答**游戏运行时问题**："现在能不能进？""这场对局怎么撮合？"
> "实例开在哪？""背包里有什么？"
>
> **Atlas NEVER owns**：角色权威数据 / 对局与战斗状态 / 玩家 Session / 数值经济与排行榜 / 账号认证。
> 上述能力可与 Atlas 集成（调度器读 Discovery 候选集、玩家服务写 Directory 事件），
> 但**永远不内建**。完整定位与模块边界见 [docs/zh/architecture.md](docs/zh/architecture.md)，
> 三态状态模型（Desired / Observed / Effective）见 [docs/zh/lifecycle.md](docs/zh/lifecycle.md)。

## 使用场景

**什么时候需要 Atlas？** 单台服务器或者玩家从不下跨服务器的游戏用不着它。当你出现以下任一情况，就是 Atlas 的用武之地：

| 场景 | 没有 Atlas 时 | 有 Atlas 时 |
| --- | --- | --- |
| **玩家登录选服** | 客户端硬编码服务器列表，停机了玩家还在点，挤爆一台无人知 | Discovery 按区域/版本/平台实时筛选在线服务器，Routing 按负载与已有角色推荐接入目标 |
| **跨服角色查询** | 玩家在多服的角色散落各处，登录后逐服轮询 | Directory 账号 → 角色跨服索引，一次查询返回全部角色 |
| **计划停机维护** | 运维手动踢人、群里发公告、祈祷没人在这时充值 | 维护窗口定时生效：`start_at` 自动进入维护、`end_at` 自动恢复，同时段自动挂 warning 公告，客户端登录即见 |
| **紧急故障公告** | 没有统一通道，公告靠客户端热更 | Admin 一条 API 发布全局/服务器级公告（info / warning / critical），生效区间可控 |
| **服务器掉线自愈** | 半死不活的服务器继续接玩家，投诉炸锅 | 心跳判活：30s 无心跳进 `suspect`、60s 进 `offline` 自动摘除；恢复心跳或重新注册自动回到线上 |
| **合服 / 迁服** | 人肉搬库、改配置、全服停机 | 迁移记录（pending / migrating / verifying / completed / failed / rolled_back）+ 一键回退状态；角色搬迁由游戏服执行，Atlas 不重放事件 |
| **多生态 / 大规模舰队** | 数百台服务器的注册表没有一个权威视图 | Registry 幂等注册 + 分片存储 + Prometheus 指标 + 占比告警，舰队状态一目了然 |

---

## 架构

```mermaid
flowchart TB
    Player["玩家客户端"]
    GW["APISIX<br/>API 网关（可选）"]

    subgraph atlas["Atlas 控制面（无状态，可多副本）"]
        REG["Registry<br/>注册 / 心跳 / 注销"]
        DISC["Discovery<br/>服务器发现"]
        DIR["Directory<br/>角色目录"]
        ROUT["Routing<br/>接入推荐"]
        ADMIN["Admin<br/>Realm / Shard / 维护 / 公告 / 迁移"]
    end

    subgraph stores["数据层"]
        direction LR
        REDIS[("Redis<br/>运行时状态")]
        PG[("PostgreSQL<br/>持久事实")]
    end

    GS["Game Server 集群"]

    Player -->|HTTPS| GW
    GW --> DISC & DIR & ROUT
    GS -->|"register / heartbeat<br/>:8081（内网）"| REG
    GS -->|"角色索引事件<br/>POST :8080"| DIR
    DIR -.->|"可选异步层"| BUS["Message Bus<br/>Kafka / NATS / RabbitMQ / Redis Streams"]
    BUS -.->|"Atlas 消费"| DIR
    REG --> REDIS & PG
    DISC -->|热点读| REDIS
    DIR & ROUT & ADMIN --> PG
```

数据层采用 **PostgreSQL + Redis** 双存储：Redis 承载高频运行时状态（心跳、负载、在线数），PostgreSQL 承载持久事实（服务器档案、拓扑、角色索引、迁移记录）。

---

## Quick Start

> [English](README.md) | **中文**

```bash
# Run with in-memory store (no dependencies)

make run

# Run tests
make test
```

## Docker 快速搭建

官方镜像在 GHCR：**`ghcr.io/cuihairu/atlas`**（`latest` 跟随 main 滚动，另有 `main` / 裸短 SHA（如 `e3f802d`） / 日期标签（如 `20261002`）；多架构 amd64 + arm64）。

一条命令起全栈（Atlas + PostgreSQL + Redis，自动建表）：

```bash
git clone https://github.com/cuihairu/atlas && cd atlas
cp .env.example .env          # 按需改镜像 tag / 数据库密码（.env 不入库）
docker compose up -d
curl http://localhost:8080/healthz      # {"status":"ok"} 即成功
```

起来的是四个容器：`atlas`（业务）、`atlas-postgres`（档案/索引持久化，数据在具名卷 `atlas_pgdata`，`down -v` 才会删）、`atlas-redis`（心跳运行时状态，易失属预期）、一次性 `migrate`（建表后退出）。开箱端口：

| 端口 | 用途 | 谁在调 |
| --- | --- | --- |
| `8080` | Discovery / Directory / Routing | 玩家客户端、网关 |
| `8081` | Registry 注册 / 心跳 | 游戏服务器 |
| `8082` | Admin / 审计 / `/metrics` | 运维 |
| `9090` | gRPC | Go SDK 可选 |

30 秒走一遍主链路：

```bash
# 注册一台游戏服务器并心跳上线
curl -X POST localhost:8081/v1/registry/servers/register -H 'Content-Type: application/json' \
  -d '{"server_id":"game-1001","name":"一区·青龙","region":"cn-east","endpoint":{"host":"10.0.1.21","port":30001},"capacity":2000}'
curl -X POST localhost:8081/v1/registry/servers/game-1001/heartbeat -H 'Content-Type: application/json' -d '{"players":843,"load":0.42}'
# 玩家侧查询
curl 'localhost:8080/v1/discovery/servers?status=online'
```

常用配置都在 `.env` + compose 环境变量里改：换镜像版本改 `ATLAS_IMAGE`（如裸短 SHA `e3f802d`，升级可控）；数据库密码改 `ATLAS_PG_PASSWORD`（敏感值只放 `.env`，该文件已被 `.gitignore` 排除）；角色写入切消息总线在 compose 的 `atlas.environment` 加 `ATLAS_EVENT_ADAPTER=redis`（复用本栈 Redis，详见 [数据同步](https://github.com/cuihairu/atlas/blob/main/docs/zh/sync.md)）。停止与清理：`docker compose down`（保留数据）/ `docker compose down -v`（连数据卷一起删）。

> 开发场景想从源码构建（不走 GHCR 镜像）用 `deployments/docker/docker-compose.yml`；多副本高可用见 `deploy/docker-compose.ha.yaml` 与[高可用文档](https://github.com/cuihairu/atlas/blob/main/docs/zh/ha.md)；Kubernetes 部署见 `deploy/k8s/README.md`。

---

## API Quick Reference

Atlas 当前暴露 55 个 REST 端点（`internal/httpapi` 中注册的 method + path 去重计数，默认配置，含审计端点），分为六组（另有 `/healthz` / `/readyz` / `/metrics` 系统端点）：

### Registry（服务器注册）

| Method | Path | 说明 |
| --- | --- | --- |
| `POST` | `/v1/registry/servers/register` | 服务器上线注册（幂等 upsert） |
| `POST` | `/v1/registry/servers/{id}/heartbeat` | 周期心跳上报（响应含真实生效状态） |
| `POST` | `/v1/registry/servers/{id}/unregister` | 服务器主动下线 |

### Discovery（服务器发现）

| Method | Path | 说明 |
| --- | --- | --- |
| `GET` | `/v1/discovery/servers` | 按 region / realm / shard / 版本 / 状态 / 平台筛选服务器列表 |
| `GET` | `/v1/discovery/servers/{id}` | 获取单个服务器详情 |
| `GET` | `/v1/discovery/announcements` | 当前生效公告（全局 + 服务器级，玩家登录时拉取） |

### Directory（角色目录）

| Method | Path | 说明 |
| --- | --- | --- |
| `GET` | `/v1/directory/accounts/{account_id}/characters` | 查询账号下所有角色（跨服） |
| `GET` | `/v1/directory/characters/{character_id}` | 查询单个角色索引 |
| `GET` | `/v1/directory/servers/{server_id}/characters` | 查询服务器上的角色索引 |
| `POST` | `/v1/directory/characters` | 写入角色索引（幂等） |
| `PATCH` | `/v1/directory/characters/{character_id}` | 更新角色索引 |
| `DELETE` | `/v1/directory/characters/{character_id}` | 删除角色索引 |

### Routing（接入推荐）

| Method | Path | 说明 |
| --- | --- | --- |
| `GET` | `/v1/routing/recommended` | 按负载/容量/已有角色推荐接入目标 |

### 跨服配置（config center）

| Method | Path | 说明 |
| --- | --- | --- |
| `GET` | `/v1/crossserver/config` | 游戏服拉取跨服配置（:8081 主路径，:8080 兼无注册网关场景；支持 ETag 条件请求） |

### Admin（运维管理，:8082，RBAC + 审计）

| Method | Path | 说明 |
| --- | --- | --- |
| `POST` | `/v1/admin/servers/{id}/maintenance` · `drain` · `enable` · `disable` · `weight` | 生命周期操作 + 路由权重（灰度放量） |
| `POST/GET/DELETE` | `/v1/admin/servers/{id}/maintenance-window` · `/v1/admin/maintenance-windows…` | 计划维护窗口（到期自动进入维护并恢复） |
| `POST/GET/DELETE` | `/v1/admin/announcements…` | 公告管理（info / warning / critical） |
| `POST/GET` | `/v1/admin/realms` · `/v1/admin/shards` | 大区 / 分片管理 |
| `POST/GET` | `/v1/admin/migrations` · `POST …/rollback` | 迁移记录与回退 |
| `GET` | `/v1/admin/stats` · `/v1/admin/audit` | 舰队统计与审计日志 |

完整请求/响应示例见 [docs/zh/api.md](docs/zh/api.md)，快速上手见 [docs/zh/api-quickstart.md](docs/zh/api-quickstart.md)。

---

## Project Structure

```text
atlas/
├── cmd/                    服务入口与工具（atlas 主服务 / crossagent / demoagents / reshard / dlq / loadgen / soakcheck）
├── internal/
│   ├── model/              领域模型（Server, Character, Status…）
│   ├── store/              存储接口
│   │   ├── memory/         内存实现（测试 + 开发）
│   │   ├── postgres/       PostgreSQL 实现
│   │   ├── mysql/          MySQL 实现
│   │   ├── redisstore/     Redis 运行时状态
│   │   └── sharded/        一致性哈希分片包装
│   ├── registry/           注册 / 心跳 / 注销
│   ├── discovery/          服务器发现
│   ├── directory/          角色目录
│   ├── routing/            接入推荐
│   ├── admin/              Admin 服务（Realm/Shard/迁移/审计…）
│   ├── audit/              审计日志环 + 可选持久化 sink
│   ├── health/             健康监控（自动掉线 + 占比告警）
│   ├── event/              事件适配器（http/redis/kafka/nats/rabbitmq）
│   ├── httpapi/            REST API handlers
│   ├── grpc/               gRPC 服务
│   ├── metrics/            Prometheus 指标
│   ├── tlsutil/            mTLS 辅助
│   ├── tracing/            请求追踪（X-Request-ID 贯通三监听口）
│   ├── crossserver/        跨服配置中心（发布 / 订阅 / 回调 / 轮询）
│   ├── fleet/              舰队实时索引（load-series / 匹配判定）
│   ├── serversconfig/      服务器配置文件托管（config-owned 记录）
│   ├── telemetry/          负载与总线序列采样（load-series / bus-series）
│   ├── config/             环境变量配置
│   ├── migration/          合服迁移编排（服务 / 编排 / 审计）
│   └── version/            版本信息
├── api/proto/              gRPC proto 定义
├── migrations/             SQL migration
├── sdk/                    六语言 SDK（go/cpp/python/js/java/csharp）
├── plugins/apisix/         APISIX 接入插件
├── dashboard/              内置管理台（前端源码与构建产物）
├── examples/               各语言可运行示例
├── deploy/                 haproxy / postgres / redis 部署配置
├── deployments/docker/     Dockerfile + docker-compose
├── docs/                   设计文档（VitePress 站点）
├── Makefile
├── .env.example
└── go.mod
```

---

## 核心能力

```text
Atlas
│
├── Registry    服务器注册 / 心跳 / 注销
├── Discovery   服务器发现 / 查询 / 推荐
├── Directory   账号-角色目录（跨服索引）
├── Routing     接入推荐
├── Admin       Realm / Shard 管理、维护窗口、公告、迁移、审计
└── Events      角色索引事件同步（Redis Streams / Kafka / NATS / RabbitMQ）
```

- **[Registry](docs/zh/api.md#registry)** — 服务器启动注册、周期心跳、主动注销
- **[Discovery](docs/zh/api.md#discovery)** — 按区域 / 大区 / 分片 / 版本 / 状态 / 平台筛选服务器
- **[Directory](docs/zh/api.md#directory)** — 账号下所有角色的跨服索引
- **[Routing](docs/zh/api.md#routing)** — 基于负载与容量推荐接入目标（同账号角色粘滞）
- **[Admin](docs/zh/api.md#admin)** — Realm / Shard 管理、维护窗口与公告联动、迁移、审计日志
- **[事件同步](docs/zh/sync.md)** — 角色索引经 Redis Streams / Kafka / NATS / RabbitMQ 解耦写入
- **[六语言 SDK](docs/zh/sdk-go.md)** — Go / C++ / Python / JS / Java / C#，自动心跳内置
- **[APISIX 插件](docs/zh/apisix.md)** — 玩家 token 鉴权注入 + 端点组限流
- **[健康告警](docs/zh/lifecycle.md)** — suspect / offline 占比阈值告警 + webhook 通知
- **[gRPC](docs/zh/api.md#grpc-api)** — 五服务 23 RPC 双传输（核心面与 REST 同源）

---

## 关键设计原则

**1. Character Directory 是 Projection，不是 Source of Truth。**

Atlas 保存角色的索引信息（`account_id` / `server_id` / `character_id` / `name` / `level` / `class_id` / `last_login_at`），用于跨服检索与展示。真正的角色数据仍然由各游戏服务器的角色数据库负责。

**2. Region / Realm / Shard 是可选 metadata，不是硬编码层级。**

不同品类（MMORPG / MOBA / SLG）的拓扑差异巨大，Atlas 不强制任何一种层级结构。见 [概念模型](docs/zh/concepts.md)。

**3. Discovery 与 Routing 在 API 层分离。**

`GET /v1/discovery/servers` 与 `GET /v1/routing/recommended` 是两件事，不合并成一个接口。

**4. Atlas Core 独立于任何网关。**

```mermaid
flowchart LR
    CORE["Atlas Core"] --> HTTP["HTTP API"]
    CORE --> GRPC["gRPC API"]
    CORE --> SDK["六语言 SDK"]
    CORE -.->|可选集成| APISIX["APISIX 插件"]
```

**5. Routing 只做"推荐 / 定位"，不做"调度 / 执行"。**

Routing 回答"该进哪台服"，不回答"怎么撮合 / 排到哪 / 实例开哪"。匹配、排队、房间、实例分配属于 Scheduler 职责，尽管它们可以读 Discovery 的候选集，但 Atlas 不内建这些决策。

**6. 服务器状态是三态：Desired / Observed / Effective。**

运维声明（维护 / 排水 / 禁用）是 Desired，心跳观测是 Observed，对外广告永远是两者的合成 Effective——互不打架，各说各话。详见 [docs/zh/lifecycle.md](docs/zh/lifecycle.md)。

**7. `metadata` 是 opaque 元数据，不是业务数据库。**

平台唯一内建的业务语义过滤通道，只承载"分类标签"级静态口径；数值型、动态的业务属性（战力、段位、进度…）归游戏数据库，Atlas 不理解也不假装理解。详见 [docs/zh/concepts.md](docs/zh/concepts.md)。

---

## 夜间构建产物

每日构建的四类原生安装包进滚动 [`nightly` release](https://github.com/cuihairu/atlas/releases/tag/nightly)，**prerelease** 通道——不是版本号发布。完整性以 `SHA256SUMS` 校验。

| 资产 | 安装 |
|---|---|
| `atlas-nightly-linux-amd64.deb` | `sudo dpkg -i atlas-nightly-linux-amd64.deb` |
| `atlas-nightly-linux-arm64.deb` | `sudo dpkg -i atlas-nightly-linux-arm64.deb` |
| `atlas-nightly-linux-x86_64.rpm` | `sudo rpm -i atlas-nightly-linux-x86_64.rpm` |
| `atlas-nightly-linux-aarch64.rpm` | `sudo rpm -i atlas-nightly-linux-aarch64.rpm` |
| `atlas-nightly-windows-amd64.zip` | 解压后运行 `atlas.exe`（旁有 env 样例） |
| `atlas-nightly-windows-amd64.msi` | `msiexec /i atlas-nightly-windows-amd64.msi` |

各产物装的都是同一个 `atlas` 控制面二进制，并附带 env 样例——deb/rpm 落在 `/etc/atlas/atlas.env`，Windows 包落在 `Program Files\Atlas`。载入样例后启动：

```sh
set -a; . /etc/atlas/atlas.env; set +a; atlas
```

每次构建的冒烟口径：amd64 二进制起服务并通过 `/healthz`；msi 在 runner 上只做结构解析（不安装）；两种包格式解包检查内容清单。arm64 包在同一 runner 交叉编译，不在该 runner 上做执行冒烟。

## 文档

| 文档 | 内容 |
| --- | --- |
| [docs/zh/architecture.md](docs/zh/architecture.md) | 整体架构、组件职责、与 APISIX 的边界 |
| [docs/zh/concepts.md](docs/zh/concepts.md) | Region / Realm / Shard / Server / Character 概念模型 |
| [docs/zh/api.md](docs/zh/api.md) | 六组 REST API + gRPC 的完整定义 |
| [docs/zh/api-quickstart.md](docs/zh/api-quickstart.md) | API 快速上手指南（curl 示例） |
| [docs/zh/scenarios.md](docs/zh/scenarios.md) | 场景导览：按运维 / 开发 / 玩家各自的痛点找入口 |
| [docs/zh/server-config.md](docs/zh/server-config.md) | 服务器信息配置化（config-owned 的舰队记录） |
| [docs/zh/config-center.md](docs/zh/config-center.md) | 跨服配置中心：发布 / 订阅 / 回调 / 轮询 |
| [docs/zh/realms-shards.md](docs/zh/realms-shards.md) | Realm 与 Shard 管理 |
| [docs/zh/operations.md](docs/zh/operations.md) | 公告与计划维护窗口 |
| [docs/zh/data-model.md](docs/zh/data-model.md) | PostgreSQL 表结构与 Redis 键设计 |
| [docs/zh/lifecycle.md](docs/zh/lifecycle.md) | 服务器生命周期状态机 |
| [docs/zh/migration.md](docs/zh/migration.md) | 合服 / 转服 / 迁服 |
| [docs/zh/sync.md](docs/zh/sync.md) | 游戏服务器到 Atlas 的数据同步 |
| [docs/zh/apisix.md](docs/zh/apisix.md) | APISIX 接入插件：玩家 token 鉴权注入 + 端点组限流 |
| [docs/zh/topology.md](docs/zh/topology.md) | 部署拓扑：单机 / 标准生产 / 大规模三档形态 |
| [docs/zh/ha.md](docs/zh/ha.md) | 高可用：心跳扇入 LB 与存储冗余 |
| [docs/zh/benchmarks.md](docs/zh/benchmarks.md) | 性能基准与回归警戒线 |
| [docs/zh/performance.md](docs/zh/performance.md) | 性能设计：生产形状压测与长稳观测（§9） |
| [docs/zh/security.md](docs/zh/security.md) | 安全模型：认证、限流、审计 |
| [docs/zh/security-audit.md](docs/zh/security-audit.md) | 安全审计记录与周期清单 |
| [docs/zh/sdk-go.md](docs/zh/sdk-go.md) | SDK 文档（六语言：Go / C++ / Python / JS / [Java](docs/zh/sdk-java.md) / [C#](docs/zh/sdk-csharp.md)） |
| [docs/zh/sdk-cpp.md](docs/zh/sdk-cpp.md) | C++ SDK（CMake 构建，同步客户端） |
| [docs/zh/sdk-python.md](docs/zh/sdk-python.md) | Python SDK |
| [docs/zh/sdk-js.md](docs/zh/sdk-js.md) | JavaScript SDK（TypeScript 源码） |
| [docs/zh/roadmap.md](docs/zh/roadmap.md) | MVP 范围与演进路线 |
| [docs/zh/source-layers-glossary.md](docs/zh/source-layers-glossary.md) | 源码分层术语表：带 file:line 锚点的实现抽象 |

---

## 路线图

**v0.1 系列已全量交付**，对外发布五个 release：

| Release | 内容 |
| --- | --- |
| [v0.1.0](https://github.com/cuihairu/atlas/releases/tag/v0.1.0) | MVP：Registry / Discovery / Directory / 健康监控 / REST API |
| [v0.1.1](https://github.com/cuihairu/atlas/releases/tag/v0.1.1) | 系列收官：Routing、gRPC 双传输、六语言 SDK、消息总线适配器、Realm/Shard 管理、维护窗口与公告、安全加固（mTLS/RBAC/审计）、高可用、角色索引分片 |
| [v0.1.2](https://github.com/cuihairu/atlas/releases/tag/v0.1.2) | 跨服配置中心（三档接入热更新）、服务器标记体系、声明式服务器配置、管理台扩展、Docker 镜像与部署腿 |
| [v0.1.3](https://github.com/cuihairu/atlas/releases/tag/v0.1.3) | v0.2 前奏：OpenTelemetry 链路追踪（root+child span 树）、六语言 SDK 巩固（错误信封/心跳排空/关联头）、memory 存储六类倒排索引 + 指令化写队列（tags 过滤三库契约）、dash 存储队列可观测（指标族 + admin 端点 + 管理台卡） |
| [v0.1.4](https://github.com/cuihairu/atlas/releases/tag/v0.1.4) | 源码二轮走查：角色删除事件幂等化、RabbitMQ 重投退避、routing 诊断 live_runtime、不安全默认启动告警、角色读路径 bench 证据、README 双语化（20 个提交） |

**明确不做**（设计决定，非待办）：Kubernetes Operator、Service Mesh、复杂调度算法、强绑定网关、角色权威数据、匹配/排队/房间、实例与 Zone 分配、玩家 Session、背包/经济/排行榜等游戏业务数据（详见 [docs/zh/roadmap.md](docs/zh/roadmap.md)「明确不做」清单）。

后续候选方向见 [docs/zh/roadmap.md](docs/zh/roadmap.md)。

---

## License

Atlas 采用 [Apache License 2.0](LICENSE) 开源。

你可以自由地使用、修改、分发 Atlas,包括商业用途;唯一的要求是保留版权与许可声明。详见 [LICENSE](LICENSE) 全文。

> 第三方依赖各自遵循其原始许可证(golang.org/x 生态、pgx、go-redis、protobuf 等),以各依赖仓库声明为准。
