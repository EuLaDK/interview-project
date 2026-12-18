# 循迹 TracePlan

**一条需求改了，哪些地方会跟着变？** 循迹帮助独立开发者和小团队找出受影响的需求、任务和历史决策。使用者能查看依据，分组批准修改，并通过代码与测试记录验收交付。

项目暂名「循迹」。本仓库目前保存产品与工程设计、依赖清单和独立的验收样本。当前优先开发 Web、Go 和 AI 服务。桌面端与移动端已初始化，暂时只展示规划占位页。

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

| 目录 | 已安装的主要开发库 | 留给开发者的工作 |
|---|---|---|
| [apps/web](apps/web/package.json) | pnpm 管理 Next.js、React、TypeScript、Tailwind CSS、Tiptap、React Flow、Lucide | 框架初始化、路由、组件、样式和 API 调用 |
| [services/api](services/api/go.mod) | Go Modules 管理 Gin、GORM、PostgreSQL 驱动、AMQP、JWT、OAuth2 和密码学工具 | 编写入口、依赖装配、鉴权、事务与队列消费 |
| [services/ai](services/ai/pyproject.toml) | uv 管理 FastAPI、Pydantic、Uvicorn、LangGraph、SQLAlchemy、Psycopg、pgvector 和 aio-pika | 服务入口、检索、工作流、供应商接入和评测 |

各应用与服务共用一个本地 Git 仓库，包管理相互独立。Go 暂用模块路径 `traceplan/api`。业务代码开始引用依赖之前，运行 `go mod tidy` 会清掉尚未使用的模块。

数据库和消息队列只安装了相关客户端库。服务端、数据库扩展、角色、迁移、OAuth、密钥、模型、网络端口和部署方式均待自行配置。第一次提交前请排除依赖目录、虚拟环境和本地密钥。依赖清单与锁文件可以纳入版本管理。
