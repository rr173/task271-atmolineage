# atmolineage — 卫星遥感大气校正参数谱系服务

## 业务背景

遥感算法工程师需要追溯一幅地表反射率产品使用的大气校正参数及其不确定性来源：产品色偏是否由过期气溶胶参数造成？服务通过条带与参数的时空匹配、误差传播与谱系快照，把"产品用了什么参数、不确定度多大、参数是否过期"固化下来。

## 核心闭环

1. **导入**：产品批次（传感器/覆盖区域/时间窗/CRS）→ 影像条带；
2. **匹配**：按条带采集时刻与覆盖区域，在有效期内选择最优气溶胶/水汽参数，生成谱系边；
3. **传播**：`u_total = sqrt(Σ(s_i·u_i)²)` 线性误差传播，得到表面反射率总不确定度；
4. **断裂检测**：参数过期/被排除 → 引用它的谱系边置为 broken（替代链断裂）；
5. **修复**：导入新版本参数替换 → 边 replaced + 新边 complete，误差收敛；
6. **发布**：谱系快照冻结活动边（不可变），批次发布后封存，拒绝任何修改。

## 状态机

| 实体 | 状态流转 |
|---|---|
| 产品批次 | `receiving → pending_trace → review → published → sealed`（可废弃） |
| 影像条带 | `imported → matched → traced → verified` |
| 大气参数 | `raw → matched → expired / spatial_mismatch / excluded` |
| 谱系边 | `candidate → complete → confirmed`（可 broken / replaced） |
| 谱系快照 | `draft → published → superseded` |

## 标准命令

```bash
CGO_ENABLED=0 GOTOOLCHAIN=local go build ./...
CGO_ENABLED=0 GOTOOLCHAIN=local go vet   ./...
CGO_ENABLED=0 GOTOOLCHAIN=local go test  ./...
go run ./cmd/atmolineage --smoke-test
go run ./cmd/atmolineage --addr :8080 --db atmolineage.db
```

## API 入口

全部路由以 `/api` 为前缀，共 32 个入口，覆盖批次/条带/参数/匹配/传播/快照/自检，详见 `BENZHI_README.md`。

## 持久化

SQLite（`modernc.org/sqlite v1.52.0`，纯 Go，CGO 无关）：`product_batches`、`image_strips`、`atmos_parameters`、`lineage_edges`、`uncertainty_items`、`lineage_snapshots`、`snapshot_edges`。开启 WAL + 外键，`--smoke-test` 验证关闭重开同一库后批次状态、谱系边、快照冻结边完整恢复。

## 目录结构

```
cmd/atmolineage/            # 入口（--addr / --db / --smoke-test）
internal/
├── model/                  # 实体、状态机、错误、BBox 几何
├── store/                  # SQLite 建表迁移 + CRUD
├── product/                # 批次与条带生命周期
├── atmos/                  # 参数校验、时空/时效判定
├── matching/               # 时空匹配、打分、边裁决、环检测、断裂刷新
├── propagate/              # 线性误差传播与报告
├── lineage/                # 谱系快照创建/发布/冻结/追溯
├── service/                # 应用编排、批次锁、自检
└── httpapi/                # HTTP 层（/api 前缀）
```
