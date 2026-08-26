# BENZHI 评测说明

基于 Go 实现的卫星遥感大气校正参数谱系后端服务，一款后端服务，完成条带与气溶胶/水汽参数的时空匹配、表面反射率不确定性的线性误差传播与替代链断裂检测，并发布不可变参数谱系快照。

## 启动

```bash
CGO_ENABLED=0 GOTOOLCHAIN=local go run ./cmd/atmolineage --addr :8080 --db atmolineage.db
```

## 自检（不启动长驻服务）

```bash
go run ./cmd/atmolineage --smoke-test
```

`--smoke-test` 会真实创建产品批次、影像条带与气溶胶/水汽参数，执行时空匹配、不确定性传播、过期断链、参数替换与谱系快照发布，关闭并重开同一数据库验证持久化与重启恢复，最后以 0 退出码结束。

## 构建门禁

```bash
CGO_ENABLED=0 GOTOOLCHAIN=local go build ./...
CGO_ENABLED=0 GOTOOLCHAIN=local go vet   ./...
CGO_ENABLED=0 GOTOOLCHAIN=local go test  ./...
go run ./cmd/atmolineage --smoke-test
```

## HTTP API（前缀 /api）

- 批次：POST/GET /api/batches、GET /api/batches/{id}、POST /api/batches/{id}/transition、POST /api/batches/{id}/begin-trace、POST /api/batches/{id}/trace
- 条带：POST/GET /api/batches/{id}/strips、POST /api/strips/{id}/match、POST /api/strips/{id}/propagate、GET /api/strips/{id}/uncertainty、GET /api/strips/{id}/edges
- 参数：POST/GET /api/parameters、GET /api/parameters/{id}、POST /api/parameters/{id}/exclude、GET /api/parameters/health
- 谱系边：GET /api/edges、POST /api/edges/{id}/confirm、POST /api/edges/{id}/replace、POST /api/edges/{id}/break
- 快照：POST /api/snapshots、GET /api/snapshots、GET /api/snapshots/{id}、POST /api/snapshots/{id}/publish、POST /api/snapshots/{id}/supersede、GET /api/snapshots/{id}/edges、GET /api/snapshots/{id}/trace/{stripCode}
- 其他：GET /api/health、GET /api/selfcheck、GET /api/batches/{id}/summary、GET /api/batches/{id}/propagation-report

## 持久化

SQLite（modernc.org/sqlite，CGO 无关）。八表：product_batches、image_strips、atmos_parameters、lineage_edges、uncertainty_items、lineage_snapshots、snapshot_edges、schema_meta。批次 code 与条带/参数/边唯一约束保证幂等；已发布快照冻结边与实时谱系解耦，重启同一数据库可恢复全部状态。
