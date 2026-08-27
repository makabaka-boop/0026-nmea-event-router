这是一个基于 Go 开发的后端服务，用于接入车载 NMEA 0183 定位报文与 JSON 状态事件，完成凭证校验、协议解析、幂等去重、规则路由与持久化留痕，并对外提供位置轨迹、事件详情与健康状态查询能力。

## 构建

```bash
go build ./...
```

## 运行

```bash
go run ./cmd/server
# 或编译后运行
go build -o bin/nmea-event-router ./cmd/server
./bin/nmea-event-router
```

默认监听 `:8080`，SQLite 数据库默认写入 `data/service.db`（启动时自动创建并迁移）。

## 测试

```bash
go test ./...
# 端到端冒烟测试
scripts/smoke_test.sh
```

## Docker 构建（评测镜像）

```bash
chmod +x build_benzhi_docker.sh
./build_benzhi_docker.sh nmea-event-router linux/amd64
./build_benzhi_docker.sh nmea-event-router linux/arm64
docker run -it nmea-event-router:latest
```

进入容器后可执行 `go build ./...`、`go test ./...` 等命令，容器内保留完整 Go 工具链且依赖已离线预下载。
