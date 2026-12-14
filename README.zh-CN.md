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
  <a href="README.md">English</a> | <b>简体中文</b>
</p>

---

## 为什么选择 Kirby？

在实际业务中，活动规则、运营策略、页面素材、权益组合等配置通常由产品或运营人员高频调整。常见方案各有局限：

- **直接用通用配置中心改 JSON**：对非研发人员门槛高、字段含义依赖外部文档，格式或枚举错误容易引发线上问题。
- **为每类业务单独开发后台页面**：每个新需求都要重复编写库表、CRUD 接口和前端表单，维护成本高。

Kirby 采用模型驱动的工作流：

1. **研发定义模型**：在平台内定义数据结构（`Structure`）、枚举（`Enum`）、类型约束与字段说明。
2. **自动生成表单**：根据模型渲染可视化校验表单（支持嵌套对象、数组、下拉选择与文件上传），便于日常编辑。
3. **安全发布与分发**：支持只读表单与配置值 JSON 对比、多环境权限隔离与原子回滚，下游业务服务通过 HTTP / gRPC 读取校验后的标准 JSON。

### 配套治理与运行时能力

- **多项目与多环境隔离**：`项目 -> 环境 -> 配置` 层级，支持项目角色（`Owner` / `Maintainer` / `Member` / `Guest`）与环境权限矩阵（读、写、发布、API Key 管理）。
- **快照与跨环境复用**：草稿与发布态分离、版本快照、跨环境导入导出与原子回滚。
- **双协议运行时**：HTTP / gRPC 配置读取接口，内置两级 Redis 缓存，使用环境专属 API Key 鉴权。
- **容器部署**：单进程 `scratch` 容器镜像，空库自动初始化表结构，支持 PostgreSQL 与 MySQL。

## 快速开始

### 方式一：Docker Compose

在本地启动完整运行栈（Kirby、PostgreSQL、Redis 与 MinIO 兼容对象存储）：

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

**环境要求**：Go 1.27+、Node.js 24+，以及运行中的 PostgreSQL（或 MySQL 8.4）、Redis 7 和已创建存储桶的 S3 兼容服务。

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
