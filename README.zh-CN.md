# Kirby

<p align="center">
  <strong>模型驱动的业务配置平台 —— 研发定模型，业务填表单，服务读 JSON。</strong>
</p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue.svg" alt="License"></a>
  <a href="https://golang.org"><img src="https://img.shields.io/badge/Go-1.27+-00ADD8.svg" alt="Go Version"></a>
  <a href="https://react.dev"><img src="https://img.shields.io/badge/React-19-61DAFB.svg" alt="React 19"></a>
  <a href="https://hub.docker.com/r/yvvlee/kirby"><img src="https://img.shields.io/badge/Docker-yvvlee%2Fkirby-2496ED.svg" alt="Docker Image"></a>
</p>

<p align="center">
  <a href="README.md">English (默认)</a> | <b>简体中文</b>
</p>

---

## 为什么选择 Kirby？

在实际业务中，大量配置（活动规则、运营策略、页面素材、权益组合等）需要由产品或运营人员高频调整。传统方案往往陷入两难：

- **直接用通用配置中心改 JSON**：对非研发人员门槛高、字段含义依赖口头约定或过期文档，少个逗号、填错枚举值就可能引发线上故障。
- **为每类业务单独开发后台页面**：每个新需求都要重复写库表、CRUD 接口和前端表单，研发成本高、迭代慢。

**Kirby 通过「模型驱动表单」解决这一矛盾：**

1. **研发定义模型**：在平台内定义配置的数据结构（Structure）、枚举（Enum）、校验规则与字段说明，让模型本身成为始终同步的活文档，不再需要写重复的后台表单页。
2. **自动生成表单**：根据模型实时渲染可视化配置表单（支持嵌套对象、数组、下拉选择、文件上传与格式校验），让非研发人员获得与专属后台一致的编辑体验。
3. **安全发布与分发**：配合草稿/发布分离、可视化 Diff、多环境权限隔离与一键回滚，保证变更可控可追溯；下游业务服务则通过低延迟 HTTP / gRPC 接口直接读取校验后的标准 JSON。

### 配套治理与运行时能力

- **多项目与多环境隔离**：严格的 `项目 -> 环境 -> 配置` 层级，支持项目角色（`Owner` / `Maintainer` / `Member` / `Guest`）与环境权限矩阵（读、写、发布、API Key 管理）。
- **快照与原子回滚**：草稿与发布态分离、可视化 Diff、版本快照、跨环境导入导出与零停机回滚。
- **高性能双协议运行时**：HTTP / gRPC 配置读取接口，内置两级 Redis 缓存，使用环境专属 API Key 鉴权。
- **极简部署**：单进程 `scratch` 容器镜像，空库自动初始化表结构，支持 MySQL 8.4 与 PostgreSQL。

## 快速开始

### 方式一：Docker Compose（推荐）

在本地一键启动完整运行栈（Kirby、MySQL、Redis 与 MinIO 兼容对象存储）：

```sh
git clone https://github.com/yvvlee/kirby.git && cd kirby
cp deploy/.env.example deploy/.env
cp deploy/config.compose.yaml deploy/config.compose.local.yaml
# 替换两个文件中的所有 CHANGE_ME，并保持凭据一致。
./scripts/compose-up.sh
```

- 打开 `http://localhost:8000/#/setup` 创建初始系统管理员。
- 停止服务：`./scripts/compose-down.sh`。

如果已有数据库、Redis 和 S3 服务，可直接通过 `--env-file` 启动容器镜像（参考 [`deploy/docker.env.example`](deploy/docker.env.example)）：

```sh
docker run --env-file /path/to/kirby.env -p 8080:8080 -p 9090:9090 yvvlee/kirby:latest
```

### 方式二：本地源码开发

**环境要求**：Go 1.27+、Node.js 24+，以及运行中的 MySQL 8.4（或 PostgreSQL）、Redis 7 和已创建存储桶的 S3 兼容服务。

```sh
mkdir -p .local
cp deploy/config.local.example.yaml .local/config.yaml
# 在 .local/config.yaml 中填写数据库、Redis 与 object_storage.s3 配置。

# 终端 1：启动 Go 后端（空库自动初始化表结构）
cd server && make dev

# 终端 2：启动 React 前端开发服务器
cd web && npm ci && KIRBY_DEV_API_TARGET=http://127.0.0.1:8080 npm run dev
```

浏览器访问 `http://localhost:15173/#/setup` 完成初始管理员设置。

## 运行时 API 示例

在控制台中为目标环境创建 API Key 后，即可读取已发布配置：

```sh
# HTTP
curl -H "X-Kirby-API-Key: YOUR_API_KEY" \
  "http://127.0.0.1:8080/api/v1/config?key=AppConfig"

# gRPC
grpcurl -plaintext \
  -H "x-kirby-api-key: YOUR_API_KEY" \
  -d '{"key":"AppConfig"}' \
  127.0.0.1:9090 kirby.runtime.v1.Api/Config
```

> API Key 绑定到具体的项目与环境，调用方只需传入配置 `key`。

## 文档索引

`docs/` 下的详细文档使用英文维护：

| 文档 | 说明 |
|---|---|
| [Deployment](docs/deployment.md) | 容器部署、环境变量、健康检查与恢复 |
| [Configuration](docs/configuration.md) | YAML 配置项参考 |
| [Docker Compose](deploy/README.md) | Compose 启动与 S3 桶配置 |
| [Authorization](docs/authorization.md) | 角色与环境权限说明 |
| [Development](docs/development.md) | 本地开发、代码生成与测试 |
| [Architecture](docs/architecture.md) | 系统设计与后端分层 |
| [Security](docs/security.md) | 认证、API Key 与限流说明 |

## 参与贡献

欢迎提交 Issue 与 Pull Request，请参阅 [CONTRIBUTING.md](CONTRIBUTING.md) 和 [Development Guide](docs/development.md)。

## 开源协议

Kirby 基于 [MIT License](LICENSE) 开源，第三方声明见 [NOTICE](NOTICE)。
