package config

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestLoadDatabasePoolConfig(t *testing.T) {
	tests := []struct {
		name     string
		idle     string
		open     string
		lifetime string
		want     DatabaseConfig
	}{
		{name: "defaults", want: DatabaseConfig{MaxIdleConns: 3, MaxOpenConns: 10, ConnMaxLifetime: 5 * time.Minute}},
		{name: "explicit", idle: "2", open: "7", lifetime: "11m", want: DatabaseConfig{MaxIdleConns: 2, MaxOpenConns: 7, ConnMaxLifetime: 11 * time.Minute}},
		{name: "explicit zero", idle: "0", open: "0", lifetime: "0", want: DatabaseConfig{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("DATABASE_PORT", "5432")
			t.Setenv("DATABASE_MAX_IDLE_CONNS", tt.idle)
			t.Setenv("DATABASE_MAX_OPEN_CONNS", tt.open)
			t.Setenv("DATABASE_CONN_MAX_LIFETIME", tt.lifetime)
			t.Setenv("DATABASE_BATCH_CHUNK_SIZE", "1000")
			cfg := &Config{}
			require.NoError(t, loadDatabaseConfig(cfg))
			require.Equal(t, tt.want.MaxIdleConns, cfg.Database.MaxIdleConns)
			require.Equal(t, tt.want.MaxOpenConns, cfg.Database.MaxOpenConns)
			require.Equal(t, tt.want.ConnMaxLifetime, cfg.Database.ConnMaxLifetime)
		})
	}
}

func TestLoadDatabasePoolConfigInvalid(t *testing.T) {
	for _, key := range []string{"DATABASE_MAX_IDLE_CONNS", "DATABASE_MAX_OPEN_CONNS", "DATABASE_CONN_MAX_LIFETIME"} {
		t.Run(key, func(t *testing.T) {
			t.Setenv("DATABASE_PORT", "5432")
			t.Setenv("DATABASE_MAX_IDLE_CONNS", "")
			t.Setenv("DATABASE_MAX_OPEN_CONNS", "")
			t.Setenv("DATABASE_CONN_MAX_LIFETIME", "")
			t.Setenv(key, "invalid")
			err := loadDatabaseConfig(&Config{})
			require.ErrorContains(t, err, "invalid "+key)
		})
	}
}

func TestLoadCORSOrigins(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  []string
	}{
		{name: "unconfigured"},
		{name: "empty entries", value: " , , "},
		{name: "whitelist", value: " https://first.example, , http://second.example:3000 ", want: []string{"https://first.example", "http://second.example:3000"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("CORS_ALLOWED_ORIGINS", tt.value)
			cfg := &Config{}
			require.NoError(t, loadCorsConfig(cfg))
			require.Equal(t, len(tt.want), len(cfg.Cors.AllowedOrigins))
			for i, origin := range tt.want {
				require.Equal(t, origin, cfg.Cors.AllowedOrigins[i])
			}
		})
	}
}
