-- Database initialization script
-- This runs automatically when the PostgreSQL container starts for the first time.
-- The application schema is managed via the `migrate` command / Migrate() in storage.

-- Ensure the database exists (already created by POSTGRES_DB env var, but kept for reference)
-- CREATE DATABASE github_actions_analytics;

-- Enable required extensions
CREATE EXTENSION IF NOT EXISTS pg_stat_statements;
