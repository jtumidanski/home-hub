# Storage

All tables are created in the PostgreSQL `auth` schema. Schema management is handled by GORM AutoMigrate on startup.

## Tables

### users

| Column              | Type      | Constraints     |
|---------------------|-----------|-----------------|
| id                  | UUID      | PRIMARY KEY     |
| email               | TEXT      | NOT NULL        |
| display_name        | TEXT      |                 |
| given_name          | TEXT      |                 |
| family_name         | TEXT      |                 |
| avatar_url          | TEXT      |                 |
| provider_avatar_url | TEXT      |                 |
| created_at          | TIMESTAMP | NOT NULL        |
| updated_at          | TIMESTAMP | NOT NULL        |

### external_identities

| Column           | Type      | Constraints |
|------------------|-----------|-------------|
| id               | UUID      | PRIMARY KEY |
| user_id          | UUID      | NOT NULL    |
| provider         | TEXT      | NOT NULL    |
| provider_subject | TEXT      | NOT NULL    |
| created_at       | TIMESTAMP | NOT NULL    |
| updated_at       | TIMESTAMP | NOT NULL    |

### oidc_providers

| Column     | Type      | Constraints |
|------------|-----------|-------------|
| id         | UUID      | PRIMARY KEY |
| name       | TEXT      | NOT NULL    |
| issuer_url | TEXT      | NOT NULL    |
| client_id  | TEXT      | NOT NULL    |
| enabled    | BOOLEAN   | NOT NULL    |
| created_at | TIMESTAMP | NOT NULL    |
| updated_at | TIMESTAMP | NOT NULL    |

### refresh_tokens

| Column     | Type      | Constraints          |
|------------|-----------|----------------------|
| id         | UUID      | PRIMARY KEY          |
| user_id    | UUID      | NOT NULL             |
| token_hash | TEXT      | NOT NULL             |
| expires_at | TIMESTAMP | NOT NULL             |
| revoked    | BOOLEAN   | NOT NULL, DEFAULT false |
| created_at | TIMESTAMP | NOT NULL             |
| updated_at | TIMESTAMP | NOT NULL             |

### api_keys

| Column       | Type         | Constraints |
|--------------|--------------|-------------|
| id           | UUID         | PRIMARY KEY |
| tenant_id    | UUID         | NOT NULL    |
| household_id | UUID         | NOT NULL    |
| user_id      | UUID         | NOT NULL    |
| name         | VARCHAR(100) | NOT NULL    |
| key_hash     | TEXT         | NOT NULL, UNIQUE |
| key_prefix   | VARCHAR(16)  | NOT NULL    |
| access_level | VARCHAR(20)  | NOT NULL    |
| expires_at   | TIMESTAMP    | |
| last_used_at | TIMESTAMP    | |
| revoked_at   | TIMESTAMP    | |
| created_at   | TIMESTAMP    | NOT NULL    |
| updated_at   | TIMESTAMP    | NOT NULL    |

## Relationships

- `external_identities.user_id` references a user.
- `refresh_tokens.user_id` references a user.
- `api_keys.user_id` references a user.

## Indexes

| Table               | Index Name            | Columns                      | Type   |
|---------------------|-----------------------|------------------------------|--------|
| users               | (auto)                | email                        | UNIQUE |
| external_identities | idx_provider_subject  | provider, provider_subject   | UNIQUE |
| refresh_tokens      | (auto)                | user_id                      | INDEX  |
| api_keys            | (auto)                | key_hash                     | UNIQUE |
| api_keys            | (auto)                | tenant_id                    | INDEX  |
| api_keys            | (auto)                | household_id                 | INDEX  |
| api_keys            | (auto)                | user_id                      | INDEX  |

## Migration Rules

- Migrations run automatically on service startup via GORM AutoMigrate.
- Migration order: users, api_keys, external_identities, oidc_providers, refresh_tokens.
- After AutoMigrate, `MigrateAvatarData` runs: copies `avatar_url` to `provider_avatar_url` where `provider_avatar_url` is empty and `avatar_url` is not a `dicebear:` descriptor, then clears `avatar_url`. Idempotent.
