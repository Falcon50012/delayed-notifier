# DelayedNotifier

Сервис отложенной доставки уведомлений.

Созданные уведомления сохраняются в PostgreSQL и обрабатываются асинхронно через RabbitMQ. Доставка выполняется воркером через поддерживаемые каналы.

## Поддерживаемые каналы

- `log`
    
- `telegram`
    

Redis используется как кэш для ускоренного чтения уведомлений по `id`.

---

## Основные возможности

- создание уведомлений и отслеживания их статусов через HTTP API;
    
- хранение уведомлений в PostgreSQL;
    
- асинхронная доставка через очередь RabbitMQ;
    
- обработка задач воркером;
    
- получение статуса уведомления через Redis с обращением к PostgreSQL при отсутствии данных;
    

---

## Архитектура

Поток обработки:

1. `POST /notify` создает уведомление и сохраняет его в PostgreSQL;
    
2. уведомление записывается в Redis для быстрого чтения;
    
3. `scheduler` периодически выбирает уведомления, готовые к отправке, из PostgreSQL;
    
4. `scheduler` публикует задачи в RabbitMQ;
    
5. `worker` читает задачи из RabbitMQ, выполняет доставку и обновляет статус;
    
6. `GET /notify/:id` сначала читает из Redis, при отсутствии — из PostgreSQL.
    

Ключевые компоненты:

- `cmd/server/main.go` — точка входа;
    
- `internal/api/handler.go` — HTTP API;
    
- `internal/storage/postgres.go` — работа с PostgreSQL;
    
- `internal/cache/redis.go` — кэш Redis;
    
- `internal/queue/queue.go` — работа с RabbitMQ;
    
- `internal/scheduler/scheduler.go` — планировщик;
    
- `internal/worker/worker.go` — обработчик задач.
    

---

## Хранилища и очередь

- **PostgreSQL** — основной источник данных;
    
- **Redis** — кэш для ускорения чтения;
    
- **RabbitMQ** — очередь для асинхронной доставки.
    

---

## Требования

- Go 1.25+
    
- PostgreSQL 16+
    
- Redis 7+
    
- RabbitMQ 3.13+
    

---

## Конфигурация

Переменные окружения:

| Переменная       | Назначение             | Значение по умолчанию                                                 |
| ---------------- | ---------------------- | --------------------------------------------------------------------- |
| `HTTP_ADDR`      | адрес HTTP-сервера     | `:8080`                                                               |
| `DATABASE_URL`   | DSN PostgreSQL         | `postgres://notifier:notifier@postgres:5432/notifier?sslmode=disable` |
| `REDIS_ADDR`     | адрес Redis            | `redis:6379`                                                          |
| `RABBITMQ_URL`   | URL RabbitMQ           | `amqp://guest:guest@rabbitmq:5672/`                                   |
| `TELEGRAM_TOKEN` | токен Telegram Bot API | ----                                                                  |

См. `.env.example`.

---

## Запуск

### Docker Compose

```bash
docker compose up --build
```

После запуска:

- Web UI и API: [http://localhost:8080/](http://localhost:8080/)
    
- RabbitMQ Management: [http://localhost:15672](http://localhost:15672/)
    

---

## API

### POST /notify

Создание уведомления.

```bash
curl -X POST http://localhost:8080/notify \
  -H 'Content-Type: application/json' \
  -d '{
    "channel":"telegram",
    "recipient":"123456789",
    "subject":"Проверка",
    "message":"Привет",
    "scheduled_at":"2026-04-23T12:00:00Z",
    "max_attempts":5
  }'
```

Поля:

- `channel` — `log` или `telegram`;
    
- `recipient` — получатель;
    
- `subject` — необязательное поле;
    
- `message` — текст сообщения;
    
- `scheduled_at` — время отправки;
    
- `max_attempts` — число попыток (по умолчанию 5).
    

---

### GET /notify/:id

Возвращает уведомление по `id`.

Поведение:

- сначала выполняется поиск в Redis;
    
- при отсутствии — запрос в PostgreSQL.
    

---

### DELETE /notify/:id

Отменяет уведомление, если оно еще не отправлено и не находится в процессе доставки.

---

### GET /notifications

Возвращает последние 200 уведомлений.

---

## Статусы уведомлений

- `pending`
    
- `processing`
    
- `delivering`
    
- `sent`
    
- `failed`
    
- `cancelled`
    

---

## Валидация

При создании уведомления проверяются:

- наличие обязательных полей;
    
- допустимый канал;
    
- длины `recipient`, `subject`, `message`;
    
- корректность `recipient` для Telegram.
    

---

# TODO

- Реализовать возможность доставки сообщений посредством Email.
    

---
