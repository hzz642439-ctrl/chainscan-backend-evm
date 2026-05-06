# 数据库性能需求分析 - chainscan-backend-evm

## 项目概述
chainscan-backend-evm 是一个多链区块链数据扫描框架，计划支持四种区块链类型：EVM、SVM、Cosmos、Tron。数据库架构设计为：**四个独立的 PostgreSQL 数据库**，每个数据库对应一种链类型，每个数据库中有多个 schema，每个 schema 对应一条具体的链。

## 数据库架构设计

### 1. 数据库划分
```
PostgreSQL 实例
├── 数据库: chainscan_evm
│   ├── schema: chain_1 (如 Ethereum)
│   ├── schema: chain_137 (如 Polygon)
│   └── schema: chain_56 (如 BSC)
├── 数据库: chainscan_svm
│   ├── schema: chain_101 (如 Solana Mainnet)
│   └── schema: chain_102 (如 Solana Testnet)
├── 数据库: chainscan_cosmos
│   ├── schema: chain_cosmoshub_4
│   └── schema: chain_osmosis_1
└── 数据库: chainscan_tron
    ├── schema: chain_tron_mainnet
    └── schema: chain_tron_shasta
```

### 2. 每个 schema 的表结构
每个 schema 包含以下核心表：
- `blocks` - 区块数据
- `transactions` - 交易数据
- `logs` - 日志数据（仅 EVM）
- `accounts` - 账户数据（SVM/Cosmos）
- `contracts` - 合约数据（EVM/Tron）

### 3. 数据模型估算

#### EVM 链数据模型
```sql
-- 区块表 (blocks)
CREATE TABLE blocks (
    chain_id INT NOT NULL,
    height BIGINT NOT NULL,
    hash CHAR(66) NOT NULL,
    parent_hash CHAR(66),
    miner CHAR(42),
    tx_count INT,
    size BIGINT,
    gas_limit NUMERIC,
    gas_used NUMERIC,
    base_fee NUMERIC,
    burnt_fees NUMERIC,
    block_reward NUMERIC,
    timestamp TIMESTAMP,
    created_at TIMESTAMP DEFAULT NOW(),
    PRIMARY KEY (chain_id, height)
);

-- 交易表 (transactions)
CREATE TABLE transactions (
    chain_id INT NOT NULL,
    hash CHAR(66) NOT NULL,
    block_height BIGINT NOT NULL,
    from_address CHAR(42),
    to_address CHAR(42),
    value NUMERIC,
    nonce BIGINT,
    transaction_index INT,
    gas_price NUMERIC,
    gas_limit BIGINT,
    gas_used BIGINT,
    status SMALLINT,
    input_data TEXT,
    timestamp TIMESTAMP,
    PRIMARY KEY (chain_id, hash)
);
```

## 数据增长规模估算

### 1. 单条链的数据增长

#### EVM 链（以 Ethereum 为例）
- **区块间隔**: 12秒
- **每日区块数**: 7,200个 (24小时 × 60分钟 × 60秒 ÷ 12秒)
- **每区块平均交易数**: 150笔
- **每日交易数**: 1,080,000笔 (7,200 × 150)

#### 数据存储估算：
- **每个区块记录大小**: ~500字节
- **每笔交易记录大小**: ~1,000字节
- **每日数据增长**:
  - 区块: 7,200 × 500字节 = 3.6 MB
  - 交易: 1,080,000 × 1,000字节 = 1.08 GB
  - **总计**: ~1.08 GB/日

#### 年度数据增长：
- **区块**: 7,200 × 365 × 500字节 = 1.31 GB/年
- **交易**: 1,080,000 × 365 × 1,000字节 = 394.2 GB/年
- **总计**: ~395.5 GB/年/链

### 2. 不同链类型的数据差异

| 链类型 | 区块间隔 | 每区块交易数 | 每日交易数 | 每日数据增长 | 年度数据增长 |
|--------|----------|--------------|------------|--------------|--------------|
| **EVM** | 12秒 | 150 | 1,080,000 | 1.08 GB | 395 GB |
| **SVM** | 0.4秒 | 3,000 | 648,000,000 | 648 GB | 236 TB |
| **Cosmos** | 6秒 | 50 | 720,000 | 0.72 GB | 263 GB |
| **Tron** | 3秒 | 200 | 5,760,000 | 5.76 GB | 2.1 TB |

**注意**: SVM (Solana) 的数据量异常庞大，需要特殊考虑。

### 3. 多链场景估算

#### 场景1：小型部署（10条链）
- 5条 EVM 链
- 2条 SVM 链（简化数据采集）
- 2条 Cosmos 链
- 1条 Tron 链

**年度数据增长**:
- EVM: 5 × 395 GB = 1.98 TB
- SVM: 2 × 10 TB（简化后）= 20 TB
- Cosmos: 2 × 263 GB = 526 GB
- Tron: 1 × 2.1 TB = 2.1 TB
- **总计**: ~24.6 TB/年

#### 场景2：中型部署（50条链）
- 30条 EVM 链
- 10条 SVM 链（简化）
- 8条 Cosmos 链
- 2条 Tron 链

**年度数据增长**:
- EVM: 30 × 395 GB = 11.85 TB
- SVM: 10 × 10 TB = 100 TB
- Cosmos: 8 × 263 GB = 2.1 TB
- Tron: 2 × 2.1 TB = 4.2 TB
- **总计**: ~118 TB/年

## 性能需求指标计算

### 1. 写入性能需求

#### 峰值写入速率
- **EVM 链**: 150 交易/区块 × 1 区块/12秒 = 12.5 交易/秒
- **SVM 链**: 3,000 交易/区块 × 1 区块/0.4秒 = 7,500 交易/秒
- **Cosmos 链**: 50 交易/区块 × 1 区块/6秒 = 8.33 交易/秒
- **Tron 链**: 200 交易/区块 × 1 区块/3秒 = 66.67 交易/秒

#### 多链并发写入
- **10条链场景**: 约 7,600 交易/秒
- **50条链场景**: 约 38,000 交易/秒

### 2. 读取性能需求

#### API 查询需求
- **区块查询**: 预计 100 QPS
- **交易查询**: 预计 500 QPS
- **地址查询**: 预计 1,000 QPS
- **聚合查询**: 预计 50 QPS

#### 总读取需求
- **峰值读取**: ~1,650 QPS
- **平均读取**: ~500 QPS

### 3. 存储性能需求

#### IOPS 需求
- **写入 IOPS**: 每笔交易约 2-3次 IO
  - 10条链: 7,600 交易/秒 × 2.5 IO/交易 = 19,000 IOPS
  - 50条链: 38,000 交易/秒 × 2.5 IO/交易 = 95,000 IOPS

- **读取 IOPS**: 查询需求 × 平均IO/查询
  - 峰值: 1,650 QPS × 5 IO/查询 = 8,250 IOPS
  - 平均: 500 QPS × 5 IO/查询 = 2,500 IOPS

#### 总 IOPS 需求
- **10条链**: 19,000 + 8,250 = 27,250 IOPS
- **50条链**: 95,000 + 8,250 = 103,250 IOPS

### 4. 内存需求

#### 数据库缓存需求
- **热数据比例**: 最近7天数据（约5-10%）
- **10条链场景**:
  - 7天数据量: 24.6 TB/年 ÷ 52周 × 1周 ≈ 473 GB
  - 缓存需求: 473 GB × 50% = 237 GB RAM

- **50条链场景**:
  - 7天数据量: 118 TB/年 ÷ 52周 × 1周 ≈ 2.27 TB
  - 缓存需求: 2.27 TB × 50% = 1.14 TB RAM

#### 连接池内存
- **最大连接数**: 500连接
- **每个连接内存**: ~10 MB
- **连接池总内存**: 500 × 10 MB = 5 GB

### 5. CPU 需求

#### 写入处理
- **每笔交易CPU消耗**: ~0.1 ms
- **10条链**: 7,600 交易/秒 × 0.1 ms = 760 ms/秒 = 0.76核心
- **50条链**: 38,000 交易/秒 × 0.1 ms = 3,800 ms/秒 = 3.8核心

#### 查询处理
- **每个查询CPU消耗**: ~5 ms
- **峰值查询**: 1,650 QPS × 5 ms = 8,250 ms/秒 = 8.25核心
- **平均查询**: 500 QPS × 5 ms = 2,500 ms/秒 = 2.5核心

#### 总 CPU 需求
- **10条链**: 0.76 + 8.25 = 9.01核心（建议 12核心）
- **50条链**: 3.8 + 8.25 = 12.05核心（建议 16核心）

## 服务器配置建议

### 1. 小型部署配置（10条链）

#### 数据库服务器
- **CPU**: 12核心/24线程（如 Intel Xeon Gold 6312U）
- **内存**: 256 GB DDR4 ECC
- **存储**:
  - **主存储**: 2× NVMe SSD 3.84 TB (RAID 1) - 用于数据和WAL
  - **性能要求**: 30,000+ IOPS，3 GB/s吞吐量
- **网络**: 10 GbE
- **预估成本**: $8,000-$12,000/年（云服务）

#### 应用服务器
- **CPU**: 8核心/16线程
- **内存**: 32 GB
- **存储**: 500 GB NVMe SSD
- **网络**: 1 GbE
- **数量**: 2-3台（负载均衡）

### 2. 中型部署配置（50条链）

#### 数据库服务器（主）
- **CPU**: 32核心/64线程（如 AMD EPYC 7543）
- **内存**: 512 GB DDR4 ECC
- **存储**:
  - **主存储**: 4× NVMe SSD 7.68 TB (RAID 10) - 120,000+ IOPS
  - **WAL存储**: 单独 NVMe SSD 1.92 TB
- **网络**: 25 GbE
- **预估成本**: $25,000-$40,000/年（云服务）

#### 只读副本（2-3台）
- **CPU**: 16核心/32线程
- **内存**: 256 GB
- **存储**: 与主服务器类似
- **用途**: 处理查询负载

#### 应用服务器集群
- **每台配置**: 16核心/32线程，64 GB内存
- **数量**: 5-8台
- **负载均衡器**: 专用负载均衡器

### 3. 大型部署配置（100+条链）

#### 数据库分片方案
- **按链类型分片**: 每个数据库类型独立集群
- **按链ID分片**: 热门链独立服务器
- **读写分离**: 1主多从架构

#### 推荐架构
```
负载均衡层
├── 应用服务器集群 (10-20台)
├── 缓存层 (Redis集群)
└── 数据库层
    ├── EVM数据库集群 (3-5节点)
    ├── SVM数据库集群 (5-8节点，特殊优化)
    ├── Cosmos数据库集群 (2-3节点)
    └── Tron数据库集群 (2-3节点)
```

## PostgreSQL 优化配置

### 1. 关键参数配置

```conf
# postgresql.conf 优化配置
max_connections = 500
shared_buffers = 64GB          # 25% of total RAM
effective_cache_size = 192GB   # 75% of total RAM
maintenance_work_mem = 2GB
checkpoint_completion_target = 0.9
wal_buffers = 16MB
default_statistics_target = 500

# 并行查询
max_worker_processes = 16
max_parallel_workers_per_gather = 8
max_parallel_workers = 16
max_parallel_maintenance_workers = 4

# 写入优化
wal_level = replica
max_wal_size = 64GB
min_wal_size = 8GB
checkpoint_timeout = 30min
```

### 2. 表分区策略

```sql
-- 按时间分区（每月一个分区）
CREATE TABLE blocks (
    -- 字段定义
) PARTITION BY RANGE (timestamp);

-- 创建每月分区
CREATE TABLE blocks_2024_01 PARTITION OF blocks
    FOR VALUES FROM ('2024-01-01') TO ('2024-02-01');

-- 索引优化
CREATE INDEX idx_blocks_timestamp ON blocks USING BRIN (timestamp);
CREATE INDEX idx_blocks_height ON blocks (height);
CREATE INDEX idx_blocks_hash ON blocks (hash);
```

### 3. 连接池配置

```yaml
# pgbouncer.ini 配置
[databases]
evm_db = host=127.0.0.1 port=5432 dbname=chainscan_evm
svm_db = host=127.0.0.1 port=5433 dbname=chainscan_svm

[pgbouncer]
pool_mode = transaction
max_client_conn = 2000
default_pool_size = 100
reserve_pool_size = 20
```

## 成本估算

### 1. 云服务成本（AWS示例）

#### 小型部署（10条链）
- **RDS PostgreSQL**: db.r6g.4xlarge (16 vCPU, 128 GB) - $2,500/月
- **EC2应用服务器**: 3× c6g.2xlarge (8 vCPU, 16 GB) - $600/月
- **EBS存储**: 10 TB gp3 - $1,200/月
- **网络传输**: 10 TB/月 - $900/月
- **总计**: ~$5,200/月 ($62,400/年)

#### 中型部署（50条链）
- **RDS PostgreSQL**: db.r6g.16xlarge (64 vCPU, 512 GB) - $10,000/月
- **只读副本**: 2× db.r6g.8xlarge - $6,000/月
- **EC2应用服务器**: 8× c6g.4xlarge - $3,200/月
- **EBS存储**: 50 TB io2 - $7,500/月
- **网络传输**: 50 TB/月 - $4,500/月
- **总计**: ~$31,200/月 ($374,400/年)

### 2. 自建服务器成本

#### 小型部署
- **服务器硬件**: $15,000一次性
- **机房托管**: $500/月
- **运维成本**: $2,000/月
- **3年总成本**: ~$100,000

#### 中型部署
- **服务器硬件**: $60,000一次性
- **机房托管**: $2,000/月
- **运维团队**: $10,000/月
- **3年总成本**: ~$500,000

## 实施建议

### 1. 分阶段实施

#### 阶段1：MVP版本
- 支持 1-2条 EVM 链
- 单数据库服务器
- 基础监控和告警
- **预算**: $10,000-20,000/年

#### 阶段2：扩展版本
- 支持 10条链（多种类型）
- 主从复制架构
- 自动化部署和监控
- **预算**: $50,000-100,000/年

#### 阶段3：生产版本
- 支持 50+条链
- 多数据库集群
- 高级监控和自动扩缩容
- **预算**: $200,000-500,000/年

### 2. 性能监控指标

#### 关键监控指标
- **数据库**: QPS、TPS、连接数、缓存命中率、锁等待
- **存储**: IOPS、吞吐量、延迟、空间使用率
- **应用**: 请求延迟、错误率、goroutine数量
- **网络**: 带宽使用、连接数、丢包率

#### 告警阈值
- CPU使用率 > 80% 持续5分钟
- 内存使用率 > 85%
- 磁盘空间 < 20%
- 查询延迟 > 500ms
- 错误率 > 1%

### 3. 备份和灾难恢复

#### 备份策略
- **全量备份**: 每周一次，保留4周
- **增量备份**: 每天一次，保留30天
- **WAL归档**: 实时归档，保留90天

#### 恢复目标
