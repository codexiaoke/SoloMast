# SoloMast

**SoloMast 是面向独立开发者（OPC）、一人公司与小团队的自托管项目与设备工作台。** 一套面板统一管理想法调研、多项目进度与记忆、外部编程 Agent 协作、多设备部署与长期 frp 中转、操作审批与用户反馈迭代。

## 核心文档

- [产品总览](./docs/产品总览.md)：产品定位、核心场景入口与已定案边界
- [产品需求大纲（PRD）](./docs/PRD.md)：第 1–9 章完整需求、17 个主责模块与 v1.0 首版范围及验收标准
- [整体架构与技术栈](./docs/整体架构与技术栈.md)：部署形态、模块分工、技术栈与架构验证清单
- [Go 服务架构设计](./docs/Go服务架构设计.md)：模块化单体分包、事务边界、River 编排与安全隔离设计
- [Git 托管与协作需求](./docs/Git托管与协作需求.md)及[技术架构与实现方案](./docs/Git技术架构与实现方案.md)涵盖应用商店启停、仓库收发、迁入、评审和数据恢复
- [开发环境与工程规范](./docs/开发环境与工程规范.md)：锁定技术栈、项目管理流程、目录全景、本地端口与 v1.0 里程碑
- [代码规范](./docs/代码规范.md)：Go、OpenAPI、React 19/TS、Electron IPC 安全与纯英文注释的完整编码规范（含正反例）
- [后端开发任务拆分](./docs/后端开发任务拆分.md)：v1.0 后端 B1–B15 细化任务拆解（M1 含接口、表结构与测试验收清单）
- [项目文档同步](./docs/项目文档同步.md)介绍 Agent 如何维护托管文档、同步 Git 提交并记录评审结论
- [Agent 协作硬规则](./AGENTS.md)：面向 AI 编码代理的精炼仓库边界与命令手册
- [项目管理调研](./docs/项目管理调研.md)：前期竞品与需求调研记录

## Linux 单机测试

使用 `make package-linux` 构建包含 Web 工作台的 Debian 13 测试包。安装、访问和验证步骤见[单机安装实测](./docs/单机安装.md)。

## 本地开发数据库（PostgreSQL 17）

```bash
docker compose -f compose.dev.yaml up -d
```

- 开发库：`postgres://solomast:solomast@127.0.0.1:5439/solomast_dev?sslmode=disable`
- 测试库：`postgres://solomast:solomast@127.0.0.1:5440/solomast_test?sslmode=disable`
