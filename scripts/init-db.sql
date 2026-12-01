-- PostgreSQL 初始化脚本
-- 由 docker-entrypoint-initdb.d 自动执行

-- 创建数据库 (如果未自动创建)
-- 注意: Docker 镜像通常会根据 POSTGRES_DB 环境变量自动创建数据库
-- 如果是手动部署，请取消注释并执行以下命令:
-- CREATE DATABASE komga;

-- 创建 UUID 扩展 (如果需要)
CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

-- 创建 pg_trgm 扩展 (用于模糊搜索优化)
CREATE EXTENSION IF NOT EXISTS pg_trgm;

-- 确认扩展已安装
SELECT extname, extversion FROM pg_extension;
