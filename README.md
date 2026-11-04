# MasCake API

Учебный HTTP backend маркетплейса тортов на Go, Chi и PostgreSQL.

## Структура

```text
cmd/api/                         запуск приложения
internal/domain/                 сущности, роли, статусы и бизнес-ошибки
internal/application/auth/       сценарии регистрации и входа
internal/ports/inbound/          интерфейсы сценариев для HTTP адаптера
internal/ports/outbound/         интерфейсы хранилища, хешера и JWT
internal/adapters/inbound/http/  Chi router, handlers и JWT middleware
internal/adapters/outbound/      pgxpool repositories и bcrypt/JWT adapters
internal/config/                 конфигурация из переменных окружения
migrations/                      Goose SQL migrations
```

Зависимости направлены внутрь: HTTP и PostgreSQL реализуют порты; Domain не импортирует HTTP, PostgreSQL или JWT. Пароль хранится только в виде bcrypt hash. HTTP DTO формируются отдельно от Domain и не включают `PasswordHash`.

## Локальный запуск

Требуются Go 1.26+ и Docker Compose.

```sh
cp .env.example .env
docker compose up -d postgres
```

Сгенерируйте JWT секрет не короче 32 байт и укажите его в `.env`:

```sh
openssl rand -base64 48
```

Загрузите переменные окружения в текущую shell-сессию:

```sh
set -a
source .env
set +a
```

Установите Goose и примените миграции:

```sh
go install github.com/pressly/goose/v3/cmd/goose@v3.29.0
goose -dir migrations postgres "$DATABASE_URL" up
```

Запустите API:

```sh
go run ./cmd/api
```

Сервер слушает `HTTP_ADDR` (по умолчанию `:8080`). При `Ctrl+C` активные HTTP запросы завершаются в течение 10 секунд, после чего закрывается пул PostgreSQL.

## HTTP API

Проверка состояния:

```sh
curl -i http://localhost:8080/health
```

Регистрация покупателя (можно передать роль `CUSTOMER` или `SELLER`):

```sh
curl -i http://localhost:8080/api/v1/auth/register \
  -H 'Content-Type: application/json' \
  -d '{"name":"Анна","email":"anna@example.com","password":"cakePass123","role":"CUSTOMER"}'
```

Вход:

```sh
curl -i http://localhost:8080/api/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"anna@example.com","password":"cakePass123"}'
```

Успешные ответы содержат `accessToken` и пользователя с полями `id`, `name`, `email`, `role`, `createdAt`. Повторная регистрация с тем же email возвращает `409`; неверный email или пароль при входе дают одинаковый `401` ответ. JWT middleware и проверка роли доступны для подключения к защищённым маршрутам, когда они появятся.

## Миграции

```sh
goose -dir migrations postgres "$DATABASE_URL" status
goose -dir migrations postgres "$DATABASE_URL" down
```
