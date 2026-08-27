# NMEA Event Router

设备定位报文解析与事件路由服务（Go）。

接收车载 NMEA 0183 定位报文和 JSON 状态事件，完成设备凭证校验、必填与格式校验、
NMEA 校验和 / JSON 字段校验、坐标范围校验、`event_id` 幂等去重、协议解析、规则路由、
动作执行与持久化留痕，并对运维人员提供位置轨迹、事件详情与健康状态查询。

## 功能

- `POST /ingest/nmea` — 上报一条 NMEA 报文（GPRMC/GPGGA/GPVTG/GPGLL/GPZDA）。
- `POST /ingest/event` — 上报一条 JSON 状态事件，`event_id` 幂等去重。
- `GET /devices/{device_id}/positions` — 查询设备位置轨迹（支持 `start_time`、`end_time`、`limit`）。
- `GET /events/{event_id}` — 查询事件详情及其路由结果。
- `GET /error-logs` — 查询错误留痕（可选 `request_id`、`limit`）。
- `GET /healthz` — 健康检查。

## 运行

```bash
go build -o bin/nmea-event-router ./cmd/server
./bin/nmea-event-router
```

默认监听 `:8080`，SQLite 数据库默认写入 `data/service.db`（自动创建并迁移）。

环境变量：

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `HTTP_ADDR` | `:8080` | HTTP 监听地址 |
| `DB_PATH` | `data/service.db` | SQLite 文件路径 |
| `TOKEN_PEPPER` | `nmea-event-router` | 设备 token 哈希盐值 |
| `MAX_PAYLOAD_BYTES` | `65536` | JSON payload 大小上限 |

## 演示凭据

启动时会自动 seed 一个演示设备：

- `device_id`: `dev-demo`
- `device_token`: `demo-token-0123456789abcdef`

以及三条默认路由规则：`store_all`、`ignition_alert`、`geofence_forward_mock`。

## 测试

```bash
go test -count=1 ./...
```

## 冒烟测试

```bash
scripts/smoke_test.sh
```

## Docker

```bash
docker build -t nmea-event-router .
docker run --rm -p 8080:8080 nmea-event-router
```

Dockerfile 使用多阶段构建静态二进制，`EXPOSE 8080`，同时兼容 `linux/arm64` 与 `linux/amd64`，
容器运行时可将 8080 映射到任意宿主机端口。
