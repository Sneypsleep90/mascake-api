# MasCake API

Учебный backend маркетплейса тортов: один Go HTTP сервис, PostgreSQL, Chi и hexagonal architecture.

## Требования

- Go 1.26
- Docker с Docker Compose
- PostgreSQL 16 (Compose запускает локальную базу)
- Goose v3 для миграций

## Архитектура

HTTP handlers разбирают DTO, получают identity из JWT context и вызывают inbound ports. Бизнес-правила находятся в Application и Domain. PostgreSQL, bcrypt и JWT реализуют outbound ports. Domain не зависит от HTTP, PostgreSQL или JWT.

```text
cmd/api/                              composition root, запуск и graceful shutdown
internal/domain/                      User, Cake, Order, роли, статусы и ошибки
internal/application/auth/            регистрация и вход
internal/application/cakes/           каталог и сценарии продавца
internal/application/orders/          создание и управление заказами
internal/ports/inbound/               AuthUseCase, CakeUseCase, OrderUseCase
internal/ports/outbound/              repositories, PasswordHasher, TokenService
internal/adapters/inbound/http/       Chi router, DTO, handlers, JWT/role middleware
internal/adapters/outbound/postgres/  pgxpool и SQL repositories
internal/adapters/outbound/security/  bcrypt и JWT adapters
internal/config/                      конфигурация из переменных окружения
migrations/                           Goose SQL migrations
```

Для изменения статуса заказа Application проверяет разрешённый переход, а PostgreSQL обновляет заказ только при совпадении seller ID и ожидаемого старого статуса. Заказы создаются SQL-командой из активной карточки: seller ID и цена берутся из PostgreSQL в момент вставки.

## Конфигурация

Скопируйте пример и задайте случайный JWT секрет длиной не менее 32 байт:

```sh
cp .env.example .env
openssl rand -base64 48
```

Вставьте сгенерированное значение в `JWT_SECRET`, затем экспортируйте настройки:

```sh
set -a
source .env
set +a
```

Основные переменные:

| Переменная | Назначение | Значение по умолчанию |
| --- | --- | --- |
| `HTTP_ADDR` | Адрес HTTP сервера | `:8080` |
| `DATABASE_URL` | DSN PostgreSQL | обязательная |
| `JWT_SECRET` | Секрет подписи access token, минимум 32 байта | обязательная |
| `JWT_ACCESS_TTL` | Срок жизни access token | `15m` |
| `LOG_LEVEL` | Уровень `debug`, `info`, `warn` или `error` | `info` |

## PostgreSQL и запуск

```sh
docker compose up -d postgres
go install github.com/pressly/goose/v3/cmd/goose@v3.29.0
goose -dir migrations postgres "$DATABASE_URL" up
go run ./cmd/api
```

Compose создаёт БД `mascake` с локальными учётными данными из `docker-compose.yml`. Для другого подключения поменяйте `DATABASE_URL`. Сервис проверяет соединение при старте. При `Ctrl+C` HTTP сервер выполняет graceful shutdown до 10 секунд и затем закрывает PostgreSQL pool.

Проверить и откатить миграцию:

```sh
goose -dir migrations postgres "$DATABASE_URL" status
goose -dir migrations postgres "$DATABASE_URL" down
```

## API

Пошаговая инструкция для Postman с описанием всех маршрутов и сквозным сценарием находится в [docs/POSTMAN.md](docs/POSTMAN.md).

Все ответы JSON. В защищённых endpoints роль и ID берутся из проверенных JWT claims; переданные клиентом поля `sellerId` и `customerId` не принимаются.

### Health и авторизация

```sh
curl -i http://localhost:8080/health

curl -i http://localhost:8080/api/v1/auth/register \
  -H 'Content-Type: application/json' \
  -d '{"name":"Анна","email":"anna@example.com","password":"cakePass123","role":"CUSTOMER"}'

curl -i http://localhost:8080/api/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"anna@example.com","password":"cakePass123"}'
```

Регистрация принимает роли `CUSTOMER` или `SELLER`. Email нормализуется; пароль должен содержать не менее 8 символов и сохраняется только как bcrypt hash. Успешный ответ содержит `accessToken` и пользователя без `passwordHash`.

### Каталог тортов

Получить активные торты (поиск по названию или описанию без учёта регистра), либо карточку по UUID:

```sh
curl -i 'http://localhost:8080/api/v1/cakes?q=chocolate'
curl -i http://localhost:8080/api/v1/cakes/CAKE_UUID
```

В ответах каталога есть `sellerName`.

Создать торт и получить собственные торты может только `SELLER`:

```sh
curl -i http://localhost:8080/api/v1/seller/cakes \
  -H 'Authorization: Bearer SELLER_ACCESS_TOKEN' \
  -H 'Content-Type: application/json' \
  -d '{"title":"Шоколадный","description":"Торт с шоколадным кремом","category":"Шоколадные","price":2500,"currencyCode":"RUB","imageUrl":"https://example.com/cake.jpg"}'

curl -i http://localhost:8080/api/v1/seller/cakes \
  -H 'Authorization: Bearer SELLER_ACCESS_TOKEN'
```

### Заказы

Создавать заказы может только `CUSTOMER`; `cakeId` передаётся в теле, покупатель — из JWT. Продавец определяется по торту, цена фиксируется на момент заказа, начальный статус — `NEW`.

```sh
curl -i http://localhost:8080/api/v1/orders \
  -H 'Authorization: Bearer CUSTOMER_ACCESS_TOKEN' \
  -H 'Content-Type: application/json' \
  -d '{"cakeId":"CAKE_UUID"}'

curl -i http://localhost:8080/api/v1/orders/my \
  -H 'Authorization: Bearer CUSTOMER_ACCESS_TOKEN'

curl -i http://localhost:8080/api/v1/seller/orders \
  -H 'Authorization: Bearer SELLER_ACCESS_TOKEN'

curl -i -X PATCH http://localhost:8080/api/v1/seller/orders/ORDER_UUID/status \
  -H 'Authorization: Bearer SELLER_ACCESS_TOKEN' \
  -H 'Content-Type: application/json' \
  -d '{"status":"ACCEPTED"}'
```

Разрешённые переходы: `NEW -> ACCEPTED`, `NEW -> REJECTED`, `ACCEPTED -> COMPLETED`. Нельзя заказать собственный или неактивный торт. Покупатель видит только свои заказы; продавец — заказы на свои торты. Недопустимый переход возвращает `409 Conflict`, неподходящая роль — `403 Forbidden`, отсутствующий или чужой заказ — `404 Not Found`.
