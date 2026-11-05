# Проверка API через Postman

Документ описывает все HTTP-маршруты, зарегистрированные в Chi Router, и порядок ручной проверки основных сценариев.

## 1. Подготовьте сервер

Из корня проекта запустите PostgreSQL, примените миграции и запустите API:

```sh
docker compose up -d postgres
goose -dir migrations postgres "$DATABASE_URL" up
go run ./cmd/api
```

Перед этим задайте переменные из `.env.example` в окружении терминала (включая `DATABASE_URL` и `JWT_SECRET`). Подробная настройка описана в [README.md](../README.md). Сервер по умолчанию доступен по адресу `http://localhost:8080`.

## 2. Настройте Postman

Создайте Environment, например `MasCake local`, со следующими переменными:

| Variable | Initial value |
| --- | --- |
| `baseUrl` | `http://localhost:8080` |
| `customerToken` | оставить пустым |
| `sellerToken` | оставить пустым |
| `cakeId` | оставить пустым |
| `orderId` | оставить пустым |

Выберите это окружение. В примерах ниже используются переменные вида `{{baseUrl}}`. Защищённые запросы отправляют `Authorization: Bearer <token>`; в Postman выберите вкладку **Authorization → Bearer Token** и укажите `{{customerToken}}` или `{{sellerToken}}` согласно роли.

Чтобы автоматически сохранить токен из ответа регистрации или входа, откройте вкладку **Scripts → Post-response** нужного запроса и добавьте:

```javascript
const body = pm.response.json();
pm.environment.set("customerToken", body.accessToken);
```

Для запроса продавца замените `customerToken` на `sellerToken`. Для сохранения созданного торта добавьте к запросу создания торта:

```javascript
const body = pm.response.json();
pm.environment.set("cakeId", body.id);
```

Для сохранения заказа добавьте к запросу создания заказа:

```javascript
const body = pm.response.json();
pm.environment.set("orderId", body.id);
```

## 3. Доступные ручки

### Состояние сервера

| Method | URL | Назначение | Авторизация |
| --- | --- | --- | --- |
| `GET` | `{{baseUrl}}/health` | Проверяет, что HTTP-сервер отвечает. | Не нужна |

Успех: `200 OK`, например `{"status":"ok"}`.

### Регистрация и вход

| Method | URL | Назначение | Авторизация |
| --- | --- | --- | --- |
| `POST` | `{{baseUrl}}/api/v1/auth/register` | Создаёт пользователя с ролью `CUSTOMER` или `SELLER` и возвращает access token. | Не нужна |
| `POST` | `{{baseUrl}}/api/v1/auth/login` | Проверяет email и пароль, выдаёт новый access token. | Не нужна |

Для обеих ручек установите `Content-Type: application/json`.

Регистрация, `POST /api/v1/auth/register`:

```json
{
  "name": "Покупатель Маскейк",
  "email": "customer@example.com",
  "password": "cakePass123",
  "role": "CUSTOMER"
}
```

Создайте второго пользователя с уникальным email и ролью `SELLER`. Имя, email и пароль обязательны; пароль должен содержать минимум 8 символов. Email сохраняется в нижнем регистре. Разрешены только роли `CUSTOMER` и `SELLER`.

Вход, `POST /api/v1/auth/login`:

```json
{
  "email": "customer@example.com",
  "password": "cakePass123"
}
```

Успешная регистрация возвращает `201 Created`, вход — `200 OK`. Оба ответа имеют вид:

```json
{
  "accessToken": "<JWT>",
  "user": {
    "id": "<UUID>",
    "name": "Покупатель Маскейк",
    "email": "customer@example.com",
    "role": "CUSTOMER",
    "createdAt": "2026-11-05T10:00:00Z"
  }
}
```

Скопируйте `accessToken` в `customerToken` либо сохраните его скриптом выше. Аналогично сохраните токен продавца в `sellerToken`. Поле `passwordHash` API не возвращает.

### Каталог тортов

| Method | URL | Назначение | Авторизация |
| --- | --- | --- | --- |
| `GET` | `{{baseUrl}}/api/v1/cakes` | Возвращает список активных тортов. | Не нужна |
| `GET` | `{{baseUrl}}/api/v1/cakes?q=шоколад` | Ищет активные торты по фрагменту названия или описания без учёта регистра. | Не нужна |
| `GET` | `{{baseUrl}}/api/v1/cakes/{{cakeId}}` | Возвращает подробности активного торта по UUID. | Не нужна |

Для поиска добавьте `q` во вкладке **Params**. Результат содержит данные торта и `sellerName` — имя продавца. Если торта с указанным ID нет в активном каталоге, API отвечает `404 Not Found`.

### Торты продавца

| Method | URL | Назначение | Авторизация |
| --- | --- | --- | --- |
| `POST` | `{{baseUrl}}/api/v1/seller/cakes` | Создаёт активный торт от имени вошедшего продавца. | Только `SELLER` |
| `GET` | `{{baseUrl}}/api/v1/seller/cakes` | Возвращает торты текущего продавца. | Только `SELLER` |

Для создания установите Bearer Token `{{sellerToken}}`, `Content-Type: application/json` и передайте тело:

```json
{
  "title": "Шоколадный торт",
  "description": "Бисквит с шоколадным кремом",
  "category": "Шоколадные",
  "price": 2500,
  "currencyCode": "RUB",
  "imageUrl": "https://example.com/chocolate-cake.jpg"
}
```

Все поля обязательны. Цена должна быть больше нуля, `currencyCode` — код из трёх заглавных латинских букв, `imageUrl` — HTTP- или HTTPS-ссылка. `sellerId` из клиента не принимается: продавец определяется по JWT. Успех — `201 Created`; сохраните из ответа `id` в `cakeId`.

### Заказы

| Method | URL | Назначение | Авторизация |
| --- | --- | --- | --- |
| `POST` | `{{baseUrl}}/api/v1/orders` | Создаёт заказ на активный торт от имени текущего покупателя. | Только `CUSTOMER` |
| `GET` | `{{baseUrl}}/api/v1/orders/my` | Возвращает заказы текущего покупателя. | Только `CUSTOMER` |
| `GET` | `{{baseUrl}}/api/v1/seller/orders` | Возвращает заказы на торты текущего продавца. | Только `SELLER` |
| `PATCH` | `{{baseUrl}}/api/v1/seller/orders/{{orderId}}/status` | Меняет статус заказа, принадлежащего текущему продавцу. | Только `SELLER` |

Создание заказа, `POST /api/v1/orders`: Bearer Token `{{customerToken}}`, `Content-Type: application/json`.

```json
{
  "cakeId": "{{cakeId}}"
}
```

Покупатель берётся из JWT, продавец и цена — из карточки торта на момент заказа. Новый заказ получает статус `NEW`. Заказать собственный или неактивный торт нельзя. Успех — `201 Created`; сохраните `id` в `orderId`.

Список покупателя: `GET /api/v1/orders/my` с `{{customerToken}}`. Список заказов продавца: `GET /api/v1/seller/orders` с `{{sellerToken}}`. Каждый пользователь видит только относящиеся к нему заказы.

Изменение статуса: `PATCH /api/v1/seller/orders/{{orderId}}/status` с `{{sellerToken}}` и телом:

```json
{
  "status": "ACCEPTED"
}
```

Допустимые переходы: `NEW → ACCEPTED`, `NEW → REJECTED`, `ACCEPTED → COMPLETED`. Каждый следующий запрос должен передавать следующий статус. Успех — `200 OK` с обновлённым заказом. Продавец не может менять заказ другого продавца.

## 4. Рекомендуемый сквозной сценарий

Выполняйте запросы в указанном порядке:

1. `GET /health` — убедитесь, что сервер отвечает.
2. Зарегистрируйте пользователя с ролью `CUSTOMER`; сохраните его токен как `customerToken`.
3. Зарегистрируйте пользователя с ролью `SELLER`; сохраните его токен как `sellerToken`.
4. С токеном продавца выполните `POST /api/v1/seller/cakes`; сохраните `id` ответа как `cakeId`.
5. Выполните `GET /api/v1/cakes` и `GET /api/v1/cakes?q=шоколад`; проверьте, что торт виден и в выдаче указано имя продавца.
6. С токеном покупателя создайте заказ через `POST /api/v1/orders`; сохраните `id` как `orderId`.
7. Проверьте `GET /api/v1/orders/my` с токеном покупателя и `GET /api/v1/seller/orders` с токеном продавца.
8. Сначала переведите заказ в `ACCEPTED`, затем отдельным запросом — в `COMPLETED`.
9. Создайте ещё один заказ и переведите его из `NEW` в `REJECTED`, чтобы проверить вторую разрешённую ветку.

## 5. Проверка авторизации и ошибок

| Ситуация | Ожидаемый ответ |
| --- | --- |
| Нет токена, токен просрочен или некорректен на защищённой ручке | `401 Unauthorized` |
| Валидный токен пользователя с неподходящей ролью | `403 Forbidden` |
| Повторная регистрация email | `409 Conflict` |
| Неправильная пара email/пароль при входе | `401 Unauthorized` с общим сообщением `invalid email or password` |
| Некорректный JSON, UUID или входные поля | `400 Bad Request` |
| Заказ или торт не найден, либо заказ принадлежит другому продавцу | `404 Not Found` |
| Недопустимый переход статуса, повторное изменение завершённого заказа или попытка заказать недоступный торт | `409 Conflict` |

Проверьте `403`, отправив запрос на `POST /api/v1/seller/cakes` с `customerToken`. Проверьте `401`, повторив защищённый запрос без Authorization. Для `409` создайте заказ, переведите его в `COMPLETED`, затем попробуйте передать ему `REJECTED`.

У API нет ручки для деактивации торта, поэтому переключить торт в неактивное состояние через Postman нельзя. Новые торты создаются активными.
