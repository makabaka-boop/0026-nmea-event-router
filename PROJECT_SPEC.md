项目文档

1. 业务目标与真实使用者
本服务面向设备接入方与运维人员。设备接入方通过 HTTP 上报车载定位 NMEA 0183 报文和 JSON 状态事件；运维人员查询设备位置轨迹、事件详情、路由结果与健康状态。业务目标：提供统一接入、凭证校验、协议解析、幂等去重、规则路由、持久化留痕与查询能力，使报文可追溯、可排障、可扩展后续告警或轨迹回放。

2. 核心业务闭环
接入 -> 设备凭证校验 -> 必填与格式校验 -> NMEA 校验和 / JSON 字段校验 -> 坐标范围校验 -> event_id 幂等去重 -> 协议解析 -> 按设备、事件类型和内容匹配路由规则 -> 执行动作 -> 持久化原始报文、解析结果、路由结果、错误留痕 -> 提供查询。闭环确保每条报文从进入到查询或失败都有完整记录。

3. 实体字段和关系
devices：id, device_id（唯一）, token_hash, enabled, created_at, updated_at。
raw_messages：id, request_id, device_id, protocol(nmea|event), raw_payload, processing_status(received|validating|parsed|routed|succeeded|failed), error_code, received_at。
positions：id, device_id, raw_message_id, nmea_sentence, latitude, longitude, fix_time, speed_kn, course, status, created_at。positions 与 raw_message 多对一。
events：id, event_id（唯一）, device_id, raw_message_id, event_type, occurred_at, payload_json, created_at。
route_rules：id, name, device_id_pattern, event_type_pattern, content_key, content_value_pattern, action(store_only|log_alert|forward_mock), priority, enabled。
route_results：id, raw_message_id, event_id, rule_id, matched, action, target, delivered, detail, created_at。
error_logs：id, request_id, stage(credential|validate|parse|route|store), code, message, context, created_at。
关系：device 一对多 raw_messages、positions、events；raw_message 可关联一个 position 或 event；route_result 关联 raw_message 和 rule。

4. 状态流转与约束
raw_message 状态由 received 开始，依次 validating、parsed、routed，最终 succeeded；任一阶段失败置 failed 并写 error_logs。events 收到后若 event_id 已存在则拒绝为 duplicate，否则处理为 succeeded。route_result 的 matched 为 true 时执行 action，action 状态为 pending -> action_ok / action_failed。设备 enabled 必须为 true。NMEA 校验和必须与 *hh 后 XOR 一致；坐标纬度 [-90,90]，经度 [-180,180]；event_id 长度 1-128 且唯一；payload JSON 对象最大 64KB；device_token 长度 16-128。

5. API 输入输出和错误语义
所有错误使用统一 JSON：{"error":{"code":"...","message":"...","request_id":"..."}}。
POST /ingest/nmea：Content-Type application/json，body 为 {"device_id":"...","device_token":"...","nmea_sentence":"$GPRMC,...*hh"}。成功 202 返回 {"request_id":"...","event_id":"...","status":"accepted"}。400 code=VALIDATION_ERROR；401 code=INVALID_CREDENTIALS；422 code=CHECKSUM_ERROR、COORDINATE_OUT_OF_RANGE、PARSE_ERROR。
POST /ingest/event：body 为 {"device_id":"...","device_token":"...","event_id":"evt_...","event_type":"ignition_on","occurred_at":"RFC3339","payload":{}}。成功 202 返回同上。重复 event_id 返回 409 code=DUPLICATE_EVENT_ID；事件类型不支持返回 422 code=UNSUPPORTED_EVENT_TYPE。
GET /devices/{device_id}/positions?start_time=&end_time=&limit=：成功 200 返回 {"device_id":"...","positions":[{"latitude":…,"longitude":…,"fix_time":"...","speed_kn":…,"course":…,"status":"..."}]}；设备不存在 404 code=DEVICE_NOT_FOUND；limit 默认 100，最大 500。
GET /events/{event_id}：成功 200 返回 {"event_id":"...","device_id":"...","event_type":"...","occurred_at":"...","payload":{},"routing_results":[]}；不存在 404 code=EVENT_NOT_FOUND。
GET /healthz：成功 200 返回 {"status":"ok","time":"..."}。

6. 持久化与变更留存
SQLite 文件默认 data/service.db，启动自动创建。连接设置 WAL、foreign_keys=ON、busy_timeout=5000。启动时执行迁移并 seed 演示设备 dev-demo 及三条默认路由规则（store_all、ignition_alert、geofence_forward_mock），保证可直接验收。写入采用事务：插入 raw_message -> 插入 position/event -> 匹配并插入 route_results -> 失败时插入 error_logs。原始报文、解析结果、路由结果、错误留痕和时间均保留，request_id 贯穿日志便于定位。

7. 模块边界
cmd/server：入口并组装配置、存储、服务与 HTTP。
internal/config：环境变量与默认值。
internal/model：模型、常量、状态枚举。
internal/store：SQLite 初始化、迁移、seed、各仓库。
internal/ingest：凭据校验、NMEA 校验和、NMEA 解析、坐标范围、事件字段校验。
internal/router：规则加载、匹配引擎、动作执行。
internal/service：IngestService、QueryService、HealthService 编排业务。
internal/httpserver：路由、中间件、统一响应与错误转换。
依赖单向：httpserver -> service -> store/router/ingest -> model，禁止反向依赖。

8. 关键测试
测试覆盖：NMEA 校验和正确与篡改；GPRMC/GPGGA 解析；坐标边界 -90/90/-180/180 与越界；设备凭证成功与失败；事件必填和 event_id 重复幂等；路由规则通配、优先级、动作执行与未命中；store 事务回滚与 error_logs 留痕；HTTP 各接口成功、400、401、404、409、422；健康检查；smoke_test 端到端。测试代码不计入规模。

9. 启动冒烟和验收场景
启动冒烟：执行 scripts/smoke_test.sh：构建二进制，trap 清理；启动服务；curl /healthz 确认 200；POST 一条合法 NMEA；POST 一条合法事件；GET 查询位置和事件；确认返回；trap 杀掉进程并清理临时 data。
验收场景：A. 合法 GPRMC 报文通过并入库，可查询位置；B. 错误校验和返回 422 且 error_logs 留痕；C. 纬度 91 返回 422；D. 重复 event_id 第二次返回 409；E. ignition_on 事件触发路由动作并写入 route_results；F. /healthz 返回 ok。

10. 0→1 最终实现计划
目标规模：约 2600 行非测试有效 Go 代码，约 25 个生产 .go 文件，一次性完成，不设二次扩写。
阶段一：初始化 go.mod、目录、config 与 model，约 3 文件。
阶段二：实现 store 迁移、SQLite 仓库与 seed，约 8 文件。
阶段三：实现 ingest 凭据、NMEA 解析与校验、事件校验，约 4 文件。
阶段四：实现 router 规则匹配与动作执行，约 3 文件。
阶段五：实现 service 编排与 httpserver 路由、中间件、响应，约 6 文件。
阶段六：实现 cmd/server/main.go 启动、Dockerfile、scripts/smoke_test.sh，并补齐关键测试（测试不计入规模）。
完成后执行 gofmt、go vet、go test ./...、go build，运行 smoke_test 验证 25 个生产 .go 文件且非测试有效代码在 2000-5000 行范围内，功能满足验收场景。Dockerfile 使用多阶段构建静态二进制，EXPOSE 8080，支持 linux/arm64 与 linux/amd64，容器运行时可将 8080 映射到任意宿主机端口。

代码质量与规模约束：不得用重复代码、死代码、空实现、无调用模块或无意义包装凑行数；每个生产文件、类型和函数都必须服务于文档中的真实业务路径，并由 API、业务服务、后台任务或启动流程实际使用。
