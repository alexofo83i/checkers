package main

import (
	"fmt"
	"log"
	"os"
	"strconv"
	"sync"
	"time"

	"gopkg.in/yaml.v3"
)

// AppConfig — тип конфигурации приложения, загружаемой из config.yaml.
// Все поля сгруппированы по секциям YAML.
type Config struct {
	Server struct {
		ListenAddr string `yaml:"listen_addr"`
		PprofAddr  string `yaml:"pprof_addr"`
		StaticDir  string `yaml:"static_dir"`
	} `yaml:"server"`

	Engine struct {
		MaxWorkers           int    `yaml:"max_workers"`
		MaxConsumerQueueSize int    `yaml:"max_consumer_queue_size"`
		MaxProducerQueueSize int    `yaml:"max_producer_queue_size"`
		MaxTimeToWait        string `yaml:"max_time_to_wait"`
		MaxLevel             int    `yaml:"max_level"`
	} `yaml:"engine"`

	Playstore struct {
		Capacity int `yaml:"capacity"`
	} `yaml:"playstore"`

	Postgres struct {
		Host     string `yaml:"host"`
		Port     int    `yaml:"port"`
		User     string `yaml:"user"`
		Password string `yaml:"password"`
		DBName   string `yaml:"dbname"`
		SSLMode  string `yaml:"sslmode"`
		Timeout  string `yaml:"timeout"`
		Pool     struct {
			MaxConns          int32  `yaml:"max_conns"`
			MinConns          int32  `yaml:"min_conns"`
			MaxConnLifetime   string `yaml:"max_conn_lifetime"`
			MaxConnIdleTime   string `yaml:"max_conn_idle_time"`
			HealthCheckPeriod string `yaml:"health_check_period"`
		} `yaml:"pool"`
	} `yaml:"postgres"`

	Cost struct {
		WeightMaterial      int `yaml:"weight_material"`
		WeightPotential     int `yaml:"weight_potential"`
		WeightThreat        int `yaml:"weight_threat"`
		WeightDefense       int `yaml:"weight_defense"`
		WeightAttack        int `yaml:"weight_attack"`
		WeightVulnerability int `yaml:"weight_vulnerability"`
		WeightCenter        int `yaml:"weight_center"`
		WeightMobility      int `yaml:"weight_mobility"`
		WeightEdge          int `yaml:"weight_edge"`
		WeightBackRow       int `yaml:"weight_back_row"`
		WeightExchange      int `yaml:"weight_exchange"`
		WeightPin           int `yaml:"weight_pin"`
	} `yaml:"cost"`

	Templates struct {
		TableHTML string `yaml:"table_html"`
		TableTmpl string `yaml:"table_tmpl"`
	} `yaml:"templates"`
}

// AppConfig — глобальный экземпляр конфигурации (имя не конфликтует с типомAppConfig).
var AppConfig = defaulAppConfig()

// configOnce / configLoaded защищают от повторной загрузки.
var (
	configMx     sync.RWMutex
	configLoaded bool
)

// defaulAppConfig возвращает конфиг со значениями по умолчанию
// (на случай, если YAML отсутствует или пуст).
func defaulAppConfig() Config {
	var c Config
	c.Server.ListenAddr = "8080"
	c.Server.PprofAddr = "8081"
	c.Server.StaticDir = "./static"
	c.Engine.MaxWorkers = 100
	c.Engine.MaxConsumerQueueSize = 1000000
	c.Engine.MaxProducerQueueSize = 1000000
	c.Engine.MaxTimeToWait = "60s"
	c.Engine.MaxLevel = 3
	c.Playstore.Capacity = 10000000
	c.Postgres.Host = "localhost"
	c.Postgres.Port = 5432
	c.Postgres.User = "postgres"
	c.Postgres.Password = "postgres"
	c.Postgres.DBName = "postgres"
	c.Postgres.SSLMode = "disable"
	c.Postgres.Timeout = "5s"
	c.Postgres.Pool.MaxConns = 110
	c.Postgres.Pool.MinConns = 10
	c.Postgres.Pool.MaxConnLifetime = "1h"
	c.Postgres.Pool.MaxConnIdleTime = "30m"
	c.Postgres.Pool.HealthCheckPeriod = "1m"
	c.Cost.WeightMaterial = 100
	c.Cost.WeightPotential = 5
	c.Cost.WeightThreat = 15
	c.Cost.WeightDefense = 20
	c.Cost.WeightAttack = 12
	c.Cost.WeightVulnerability = -30
	c.Cost.WeightCenter = 3
	c.Cost.WeightMobility = 2
	c.Cost.WeightEdge = -2
	c.Cost.WeightBackRow = 4
	c.Cost.WeightExchange = 25
	c.Cost.WeightPin = 15
	c.Templates.TableHTML = "table.html"
	c.Templates.TableTmpl = "table.tmpl"
	return c
}

// LoadConfig читает YAML-файл по пути path и заполняет глобальный ApAppConfig.
// Порядок: значения по умолчанию -> YAML -> валидация.
// Повторный вызов — no-op (конфиг уже загружен).
// Если файл не найден — используются значения по умолчанию (с предупреждением).
func LoadConfig(path string) error {
	configMx.Lock()
	defer configMx.Unlock()

	if configLoaded {
		return nil
	}

	cfg := defaulAppConfig()

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			log.Printf("config: file %q not found, using defaults", path)
		} else {
			return fmt.Errorf("config: read %q: %w", path, err)
		}
	} else {
		if err := yaml.Unmarshal(data, &cfg); err != nil {
			return fmt.Errorf("config: parse %q: %w", path, err)
		}
	}

	if err := validateAppConfig(&cfg); err != nil {
		return fmt.Errorf("config: validate: %w", err)
	}

	AppConfig = cfg
	configLoaded = true
	log.Printf("config: loaded from %q", path)
	return nil
}

// validateAppConfig проверяет корректность значений и парсит длительности.
func validateAppConfig(c *Config) error {
	if c.Server.ListenAddr == "" {
		return fmt.Errorf("server.listen_addr is empty")
	}
	if c.Server.PprofAddr == "" {
		return fmt.Errorf("server.pprof_addr is empty")
	}
	if c.Engine.MaxWorkers <= 0 {
		return fmt.Errorf("engine.max_workers must be > 0")
	}
	if c.Engine.MaxConsumerQueueSize <= 0 {
		return fmt.Errorf("engine.max_consumer_queue_size must be > 0")
	}
	if c.Engine.MaxProducerQueueSize <= 0 {
		return fmt.Errorf("engine.max_producer_queue_size must be > 0")
	}
	if c.Engine.MaxLevel < 0 {
		return fmt.Errorf("engine.max_level must be >= 0")
	}
	if _, err := time.ParseDuration(c.Engine.MaxTimeToWait); err != nil {
		return fmt.Errorf("engine.max_time_to_wait: %w", err)
	}
	if c.Playstore.Capacity <= 0 {
		return fmt.Errorf("playstore.capacity must be > 0")
	}
	if c.Postgres.Port <= 0 || c.Postgres.Port > 65535 {
		return fmt.Errorf("postgres.port out of range: %d", c.Postgres.Port)
	}
	if _, err := time.ParseDuration(c.Postgres.Timeout); err != nil {
		return fmt.Errorf("postgres.timeout: %w", err)
	}
	if _, err := time.ParseDuration(c.Postgres.Pool.MaxConnLifetime); err != nil {
		return fmt.Errorf("postgres.pool.max_conn_lifetime: %w", err)
	}
	if _, err := time.ParseDuration(c.Postgres.Pool.MaxConnIdleTime); err != nil {
		return fmt.Errorf("postgres.pool.max_conn_idle_time: %w", err)
	}
	if _, err := time.ParseDuration(c.Postgres.Pool.HealthCheckPeriod); err != nil {
		return fmt.Errorf("postgres.pool.health_check_period: %w", err)
	}
	return nil
}

// ─────────────────────────────────────────────────────────────────────────────
// Удобные аксессоры для разбора длительностей.
// Паника при некорректном значении исключена: validatAppConfig уже проверил.
// ─────────────────────────────────────────────────────────────────────────────

func (c Config) MaxTimeToWaitDuration() time.Duration {
	d, _ := time.ParseDuration(c.Engine.MaxTimeToWait)
	return d
}

func (c Config) MaxTimeToWaitInt() int {
	d, _ := strconv.Atoi(c.Engine.MaxTimeToWait)
	return d
}

func (c Config) PostgresTimeout() time.Duration {
	d, _ := time.ParseDuration(c.Postgres.Timeout)
	return d
}

func (c Config) PostgresMaxConnLifetime() time.Duration {
	d, _ := time.ParseDuration(c.Postgres.Pool.MaxConnLifetime)
	return d
}

func (c Config) PostgresMaxConnIdleTime() time.Duration {
	d, _ := time.ParseDuration(c.Postgres.Pool.MaxConnIdleTime)
	return d
}

func (c Config) PostgresHealthCheckPeriod() time.Duration {
	d, _ := time.ParseDuration(c.Postgres.Pool.HealthCheckPeriod)
	return d
}
