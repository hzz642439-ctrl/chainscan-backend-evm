# Ethereum 主网扫描和查询性能需求分析

## 概述
针对 Ethereum 主网 24,725,703 个区块的完整历史数据扫描，以及相关的查询功能（区块详情、交易详情、地址查询等），分析数据库和服务器需求。

## 数据规模分析

### 1. 区块数量
- **总区块数**: 24,725,703 个（截至分析时）
- **每日新增**: ~7,200 个区块（12秒出块间隔）
- **每月新增**: ~216,000 个区块
- **每年新增**: ~2,628,000 个区块

### 2. 交易数量估算
- **平均每区块交易数**: 150 笔（历史平均值）
- **总交易数**: 24,725,703 × 150 = **3,708,855,450 笔交易**（约37亿笔）
- **每日新增交易**: 7,200 × 150 = 1,080,000 笔
- **每月新增交易**: 32,400,000 笔
- **每年新增交易**: 394,200,000 笔

### 3. 地址数量估算
- **唯一地址数**: 约 2.5 亿个（实际数据）
- **活跃地址数**: 约 50 万个/日

## 存储需求计算

### 1. 原始数据存储需求

#### 区块表存储
- **每条区块记录大小**: 约 500 字节
- **总区块数据**: 24,725,703 × 500 字节 = 12.36 GB
- **索引大小**: 约为主数据的 30% = 3.71 GB
- **区块表总存储**: 16.07 GB

#### 交易表存储
- **每笔交易记录大小**: 约 1,200 字节（包含扩展字段）
- **总交易数据**: 3,708,855,450 × 1,200 字节 = 4,450.63 GB ≈ **4.35 TB**
- **索引大小**: 约为主数据的 50% = 2.18 TB
- **交易表总存储**: 6.53 TB

#### 日志表存储（如果需要）
- **每笔交易平均日志数**: 2 条
- **每条日志大小**: 800 字节
- **总日志数**: 3,708,855,450 × 2 = 7,417,710,900 条
- **日志数据**: 7,417,710,900 × 800 字节 = 5,934.17 GB ≈ **5.79 TB**
- **索引大小**: 约 2.90 TB
- **日志表总存储**: 8.69 TB

### 2. 聚合表存储

#### 地址余额表
- **每个地址记录**: 200 字节
- **地址数量**: 2.5 亿
- **存储需求**: 250,000,000 × 200 字节 = 50 GB
- **索引**: 15 GB
- **总计**: 65 GB

#### 统计表
- **每日统计**: 100 字节/天 × 365天 × 8年 = 292 KB
- **每月统计**: 200 字节/月 × 96月 = 19.2 KB
- **总计**: 可忽略

### 3. 总存储需求汇总

| 数据表 | 主数据 | 索引 | 小计 | 备注 |
|--------|--------|------|------|------|
| 区块表 | 12.36 GB | 3.71 GB | 16.07 GB | 历史数据 |
| 交易表 | 4.35 TB | 2.18 TB | 6.53 TB | 核心数据 |
| 日志表 | 5.79 TB | 2.90 TB | 8.69 TB | 可选，但重要 |
| 地址表 | 50 GB | 15 GB | 65 GB | 查询优化 |
| **总计** | **10.21 TB** | **5.09 TB** | **15.30 TB** | |

**实际考虑因素**:
- **压缩率**: PostgreSQL 压缩可减少 30-50% 存储
- **WAL 日志**: 需要额外 20-30% 空间
- **临时空间**: 维护操作需要 10-20% 额外空间
- **安全冗余**: RAID/备份需要 100% 额外空间

**推荐存储配置**: **30-40 TB 可用空间**

## 查询性能需求分析

### 1. 查询类型和频率

#### 高频查询（> 100 QPS）
1. **区块查询**
   - 按高度查询: 40 QPS
   - 按哈希查询: 30 QPS
   - 最新区块: 30 QPS

2. **交易查询**
   - 按哈希查询: 50 QPS
   - 按区块查询: 30 QPS

3. **地址查询**
   - 余额查询: 100 QPS
   - 交易历史: 80 QPS

#### 中频查询（10-100 QPS）
1. **统计查询**
   - 网络统计: 20 QPS
   - Gas 价格: 15 QPS
   - 交易量: 10 QPS

2. **搜索查询**
   - 地址搜索: 25 QPS
   - 交易搜索: 20 QPS

#### 低频查询（< 10 QPS）
1. **分析查询**
   - 时间范围分析: 5 QPS
   - 聚合统计: 3 QPS
   - 复杂分析: 1 QPS

### 2. 查询性能要求

| 查询类型 | 平均响应时间 | 峰值响应时间 | 并发数 |
|----------|--------------|--------------|--------|
| 简单查询 | < 50 ms | < 200 ms | 100 |
| 中等查询 | < 200 ms | < 1 s | 50 |
| 复杂查询 | < 2 s | < 5 s | 10 |
| 分析查询 | < 10 s | < 30 s | 5 |

### 3. 总 QPS 需求
- **峰值 QPS**: 约 450 QPS
- **平均 QPS**: 约 200 QPS
- **95百分位延迟**: < 500 ms

## 数据库架构设计

### 1. 表结构设计

#### 核心表
```sql
-- 区块表（分区按高度范围）
CREATE TABLE blocks (
    height BIGINT NOT NULL,
    hash CHAR(66) NOT NULL,
    parent_hash CHAR(66),
    miner CHAR(42),
    difficulty NUMERIC(38,0),
    total_difficulty NUMERIC(38,0),
    size INTEGER,
    gas_limit BIGINT,
    gas_used BIGINT,
    base_fee_per_gas BIGINT,
    timestamp TIMESTAMP NOT NULL,
    extra_data BYTEA,
    -- 索引字段
    PRIMARY KEY (height)
) PARTITION BY RANGE (height);

-- 交易表（分区按区块高度）
CREATE TABLE transactions (
    hash CHAR(66) NOT NULL,
    block_height BIGINT NOT NULL,
    block_hash CHAR(66),
    "from" CHAR(42),
    "to" CHAR(42),
    value NUMERIC(38,0),
    nonce BIGINT,
    transaction_index INTEGER,
    gas_price BIGINT,
    gas_limit BIGINT,
    gas_used BIGINT,
    input_data BYTEA,
    v SMALLINT,
    r CHAR(66),
    s CHAR(66),
    type SMALLINT,
    max_fee_per_gas BIGINT,
    max_priority_fee_per_gas BIGINT,
    -- 索引字段
    PRIMARY KEY (hash)
) PARTITION BY RANGE (block_height);

-- 地址余额表（热表）
CREATE TABLE address_balances (
    address CHAR(42) NOT NULL,
    balance NUMERIC(38,0) NOT NULL,
    nonce BIGINT NOT NULL,
    last_updated_block BIGINT NOT NULL,
    last_updated_time TIMESTAMP NOT NULL,
    PRIMARY KEY (address)
);
```

### 2. 分区策略

#### 按高度范围分区
```sql
-- 每100万区块一个分区
CREATE TABLE blocks_0_1m PARTITION OF blocks
    FOR VALUES FROM (0) TO (1000000);

CREATE TABLE blocks_1m_2m PARTITION OF blocks
    FOR VALUES FROM (1000000) TO (2000000);

-- ... 以此类推，共25个分区
```

#### 按时间分区（可选）
```sql
-- 每年一个分区
CREATE TABLE blocks_2015 PARTITION OF blocks
    FOR VALUES FROM ('2015-01-01') TO ('2016-01-01');
```

### 3. 索引策略

#### 必须索引
```sql
-- 区块表
CREATE INDEX idx_blocks_hash ON blocks USING HASH (hash);
CREATE INDEX idx_blocks_timestamp ON blocks USING BRIN (timestamp);
CREATE INDEX idx_blocks_miner ON blocks (miner);

-- 交易表
CREATE INDEX idx_txs_block_height ON transactions (block_height);
CREATE INDEX idx_txs_from ON transactions ("from");
CREATE INDEX idx_txs_to ON transactions ("to");
CREATE INDEX idx_txs_block_hash ON transactions (block_hash);

-- 复合索引
CREATE INDEX idx_txs_from_block ON transactions ("from", block_height DESC);
CREATE INDEX idx_txs_to_block ON transactions ("to", block_height DESC);
```

#### 选择性索引
```sql
-- 用于特定查询模式
CREATE INDEX idx_txs_value ON transactions (value DESC) WHERE value > 0;
CREATE INDEX idx_blocks_gas_used ON blocks (gas_used DESC);
```

## 性能需求计算

### 1. 读取性能需求

#### IOPS 需求
- **简单查询**: 平均 2-3次 IO/查询
- **中等查询**: 平均 5-10次 IO/查询  
- **复杂查询**: 平均 20-50次 IO/查询

**计算**:
- 峰值 450 QPS × 平均 8 IO/查询 = 3,600 IOPS
- 考虑缓存命中率 80%，实际磁盘 IOPS = 3,600 × 20% = 720 IOPS
- **推荐**: 2,000+ 可持续 IOPS

#### 吞吐量需求
- 平均每查询返回 5 KB 数据
- 峰值 450 QPS × 5 KB = 2.25 MB/s
- 网络开销和协议开销 ×2 = 4.5 MB/s
- **推荐**: 100+ MB/s 读取吞吐量

### 2. 写入性能需求

#### 实时数据同步
- **新区块率**: 1区块/12秒 = 0.083 区块/秒
- **新交易率**: 150交易/12秒 = 12.5 交易/秒
- **写入量**: 可忽略不计

#### 历史数据导入
- **目标**: 3-6个月完成历史数据导入
- **总数据量**: 15.3 TB
- **每日导入量**: 15.3 TB ÷ 180天 = 85 GB/天
- **写入速度**: 85 GB ÷ 86400秒 = 1 MB/s（平均）
- **批量导入时**: 需要 100+ MB/s 写入速度

### 3. 内存需求

#### 数据库缓存
- **热数据**: 最近30天数据
- **30天数据量**:
  - 区块: 216,000 × 500字节 = 108 MB
  - 交易: 32,400,000 × 1,200字节 = 38.88 GB
  - 地址余额: 全量 65 GB
  - **总计**: ~104 GB

- **缓存目标**: 缓存 50% 热数据
- **缓存需求**: 104 GB × 50% = 52 GB

#### 共享缓冲区
- **推荐**: 总内存的 25%
- 对于 256 GB 系统: 64 GB shared_buffers

#### 工作内存
- **排序/哈希操作**: 4-8 GB
- **连接内存**: 500连接 × 10 MB = 5 GB
- **操作系统**: 8-16 GB

#### 总内存需求
- **最小**: 128 GB
- **推荐**: 256 GB
- **理想**: 512 GB（用于完全缓存热数据）

### 4. CPU 需求

#### 查询处理
- **简单查询**: 0.5 ms CPU时间
- **中等查询**: 5 ms CPU时间
- **复杂查询**: 50 ms CPU时间

**计算**:
- 峰值 450 QPS × 加权平均 5 ms = 2,250 ms/秒 = 2.25核心
- 考虑并行查询和后台任务 ×3倍 = 6.75核心

#### 写入处理
- **历史数据导入**: 1核心（批量处理）
- **实时同步**: 0.1核心

#### 总 CPU 需求
- **持续需求**: 8核心
- **峰值需求**: 16核心
- **推荐**: 24-32核心（考虑未来增长）

## 服务器配置建议

### 1. 生产级配置

#### 数据库服务器
- **CPU**: 32核心/64线程（如 AMD EPYC 7543 或 Intel Xeon Gold 6338）
- **内存**: 256 GB DDR4 ECC（可扩展至512 GB）
- **存储**:
  - **主存储**: 4× NVMe SSD 7.68 TB (RAID 10) - 总容量 15.36 TB，性能 200,000+ IOPS
  - **WAL存储**: 单独 NVMe SSD 1.92 TB - 用于写日志
  - **备份存储**: 大容量 HDD 或对象存储
- **网络**: 25 GbE（建议 40 GbE）
- **操作系统**: Ubuntu 22.04 LTS 或 RHEL 8

#### 应用服务器（2-4台）
- **CPU**: 16核心/32线程
- **内存**: 64 GB
- **存储**: 1 TB NVMe SSD
- **网络**: 10 GbE
- **负载均衡**: HAProxy 或 Nginx

#### 缓存服务器（Redis）
- **内存**: 128 GB
- **持久化**: 512 GB SSD
- **集群**: 3节点哨兵模式

### 2. 成本优化配置

#### 数据库服务器
- **CPU**: 24核心/48线程
- **内存**: 128 GB
- **存储**: 2× NVMe SSD 3.84 TB (RAID 1) - 100,000+ IOPS
- **网络**: 10 GbE

#### 应用服务器（2台）
- **CPU**: 8核心/16线程
- **内存**: 32 GB
- **存储**: 500 GB NVMe SSD

### 3. 云服务配置（AWS示例）

#### 生产配置
- **RDS PostgreSQL**:
  - 实例类型: db.r6g.8xlarge (32 vCPU, 256 GB)
  - 存储: io2 Block Express 20 TB (160,000 IOPS)
  - 多AZ部署: 是
  - **月成本**: ~$15,000-20,000

- **EC2应用服务器**:
  - 实例类型: c6g.4xlarge (16 vCPU, 32 GB) × 3
  - 存储: gp3 1 TB
  - **月成本**: ~$1,500

- **ElastiCache Redis**:
  - 实例类型: r6g.4xlarge (16 vCPU, 128 GB) × 3
  - **月成本**: ~$3,000

- **总月成本**: ~$20,000-25,000

#### 开发/测试配置
- **RDS PostgreSQL**: db.r6g.large (2 vCPU, 16 GB) - $300/月
- **EC2应用服务器**: t3.medium × 2 - $100/月
- **总月成本**: ~$500

## PostgreSQL 优化配置

### 1. 关键参数配置

```conf
# postgresql.conf
max_connections = 500
shared_buffers = 64GB                    # 25% of 256GB
effective_cache_size = 192GB             # 75% of 256GB
maintenance_work_mem = 2GB
checkpoint_completion_target = 0.9
wal_buffers = 16MB
default_statistics_target = 500
random_page_cost = 1.1                   # SSD优化
effective_io_concurrency = 200           # SSD优化

# 并行查询
max_worker_processes = 32
max_parallel_workers_per_gather = 16
max_parallel_workers = 32
max_parallel_maintenance_workers = 8
parallel_leader_participation = off

# 写入优化
wal_level = replica
max_wal_size = 64GB
min_wal_size = 8GB
checkpoint_timeout = 30min
checkpoint_warning = 5min

# 内存优化
work_mem = 64MB
hash_mem_multiplier = 2.0
maintenance_work_mem = 2GB
autovacuum_work_mem = 1GB

# 自动清理
autovacuum = on
autovacuum_max_workers = 6
autovacuum_vacuum_cost_limit = 2000
autovacuum_vacuum_scale_factor = 0.05
autovacuum_analyze_scale_factor = 0.02
```

### 2. 扩展和插件

```sql
-- 常用扩展
CREATE EXTENSION IF NOT EXISTS btree_gin;
CREATE EXTENSION IF NOT EXISTS btree_gist;
CREATE EXTENSION IF NOT EXISTS pg_stat_statements;
CREATE EXTENSION IF NOT EXISTS pg_prewarm;
CREATE EXTENSION IF NOT EXISTS timescaledb;  -- 用于