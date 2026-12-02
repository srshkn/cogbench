# cogbench/

.DEFAULT_GOAL := help

# -------------------------------------------------------------------------
# CONSTANTS

# Migrations
MIGRATIONS_DIR := internal/storage/db/migrations


# -------------------------------------------------------------------------
# PHONY

# Base
.PHONY: help

# Generation
.PHONY: sql-gen

# Migrations
.PHONY: migrate-create migrate-up migrate-down migrate-version

# -------------------------------------------------------------------------
# BASE

help:
	@echo "CogBench"
	@echo ""
	@echo "Usage:"
	@echo "  make <target>"
	@echo ""
	@echo "Generation:"
	@echo "  sql-gen              Generate Go code from SQL queries"
	@echo ""
	@echo "Migrations:"
	@echo "  migrate-create       Create a new migration (name=<migration_name>)"
	@echo "  migrate-up           Apply all pending migrations"
	@echo "  migrate-down         Roll back the last migration"
	@echo "  migrate-version      Show current migration version"

# -------------------------------------------------------------------------
# GENERATION

sql-gen:
	sqlc generate

# -------------------------------------------------------------------------
# MIGRATIONS

migrate-create:
	@test -n "$(name)" || \
		(echo "Usage: make migrate-create name=add_user_status" && exit 1)
	migrate create \
		-ext sql \
		-dir $(MIGRATIONS_DIR) \
		-seq \
		$(name)

migrate-up:
	migrate \
		-path $(MIGRATIONS_DIR) \
		-database "$(DATABASE_URL)" \
		up

migrate-down:
	migrate \
		-path $(MIGRATIONS_DIR) \
		-database "$(DATABASE_URL)" \
		down 1

migrate-version:
	migrate \
		-path $(MIGRATIONS_DIR) \
		-database "$(DATABASE_URL)" \
		version
