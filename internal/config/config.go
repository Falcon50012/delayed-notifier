package config

import "github.com/ilyakaznacheev/cleanenv"

type Config struct {
	HTTPAddr    string `env:"HTTP_ADDR"    env-default:":8080"`
	DatabaseURL string `env:"DATABASE_URL"`
	RedisAddr   string `env:"REDIS_ADDR"   env-default:"redis:6379"`
	RabbitMQURL string `env:"RABBITMQ_URL" env-default:"amqp://guest:guest@rabbitmq:5672/"`

	TelegramToken string `env:"TELEGRAM_TOKEN"`
}

func Load() (*Config, error) {
	var cfg Config
	if err := cleanenv.ReadEnv(&cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}
