# 循迹 TracePlan

**一条需求改了，哪些地方会跟着变？** 循迹帮助独立开发者和小团队找出受影响的需求、任务和历史决策。使用者能查看依据，分组批准修改，并通过代码与测试记录验收交付。

当前可运行本地 Web 演示。Next.js 展示项目，Go 负责账号、权限和 PostgreSQL 事务，Python 用本地规则分析邀请链接变更。无需 DeepSeek 密钥。

## 在 Windows 上运行

已配置本地环境后，在仓库根目录的 PowerShell 运行 `./scripts/start-local.ps1`，打开 [循迹](http://127.0.0.1:3000)。脚本会跳过正在运行的服务。首次使用请注册，首个账号成为示例项目负责人。其他账号注册后，由负责人在「项目设置」中按邮箱授权。

从「项目概览」进入「分析变更影响」，提交默认的 24 小时提案。确认重发规则后预览四条差异，再批准发布。到「决策记录」查看审批依据，或打开「AI 助手」询问为什么不能重发原链接。

换电脑时先看 [本地运行与三端代码导读](docs/本地运行与三端代码导读.md)。里面包含安装步骤、数据库初始化、请求流程和可回滚测试。

## 后续客户端计划

两个客户端各自管理依赖，可独立启动。业务功能和接口接入留待后续迭代。

| 客户端 | 选型 | 状态 | 在对应目录启动 |
|---|---|---|---|
| [桌面端](apps/desktop/README.md) | Electron、React、TypeScript、Vite、Tailwind CSS | 规划中 | `pnpm dev` |
| [移动端](apps/mobile/README.md) | Expo、React Native、TypeScript | 规划中 | `pnpm start` |

## 先看这一个例子

团队把邀请有效期从 7 天缩短为 24 小时。邮件模板仍写着 7 天，定时任务还会在 48 小时后重发原链接。这两项必然冲突。另一条需求只说 72 小时后“可再次邀请”，要先查清是否签发新链接。系统应让负责人确认这条规则，再批准受影响的修改。

[打开可编辑的 draw.io 双页图](docs/diagrams/traceplan.drawio)　·　[系统总览 PNG](docs/diagrams/overview.png)　·　[变更审批时序 PNG](docs/diagrams/approval.png)

![Web、Go、Python 的职责与数据边界](docs/diagrams/overview.png)

## 从哪里开始

| 想解决的问题 | 阅读入口 |
|---|---|
| 哪些能力需要在求职前演示，哪些属于完整 Web 版 | [产品需求和验收标准](docs/PRD.md) |
| 第一次练习做什么，面试怎么讲 | [学习与交付计划](docs/learning.md) |
| “审批”和“验收”具体差在哪里 | [业务词汇表](CONTEXT.md) |
| 哪一层负责权限、审批、异步投递和检索 | [工程架构](docs/architecture.md) |
| 两个浏览器标签同时编辑一张卡片时，如何避免覆盖 | [数据模型与并发规则](docs/data-model.md) |
| 请求字段、错误码和返回结构怎么约定 | [OpenAPI 设计草案](contracts/openapi.yaml) |
| 如何衡量漏报、误报和越权引用 | [7 条合成验收样本](evals/README.md) |
| 为什么分开保存正式数据和索引，为什么引入队列 | [数据所有权](docs/adr/0001-data-ownership.md) · [事件投递](docs/adr/0002-events.md) |

## 依赖与练习边界

| 目录 | 技术栈 | 本地演示范围 |
|---|---|---|
| [apps/web](apps/web/package.json) | Next.js、React、TypeScript、Tailwind CSS、Lucide | 独立路由、需求编辑、分析、审批、任务、引用、权限和问答 |
| [services/api](services/api/go.mod) | Gin、GORM、PostgreSQL、bcrypt | 会话、项目角色、需求快照、后台任务、发布事务和幂等回执 |
| [services/ai](services/ai/pyproject.toml) | FastAPI、Pydantic、Uvicorn | 邀请时限模拟分析、引用原文和重发疑点 |

当前限于本机的 W-1 / P-1 演示。多工作空间、单资料授权、真实模型、向量索引、RabbitMQ、GitHub 集成与交付验收仍属于设计计划。请勿将本地服务直接暴露在公网。
