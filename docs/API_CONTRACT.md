# Контракт API для приложения MAS Cake

Версия 1.1, 3 декабря 2026 года. Исправления F01/F04/F05/G01: [окончательный контракт для Android](ANDROID_QA_FIXES_CONTRACT.md).

Приложению нужен API одной кондитерской: общая авторизация `/api/v1/auth/*`, профиль `/api/v1/me`, магазин `/api/v1/shop/*` и публичные изображения `/uploads/*`. Все основные маршруты ниже уже присутствуют в текущем Go backend. Реализовывать второй набор маршрутов для тех же экранов не требуется. Отсутствующие расширения вынесены отдельно в конец.

Машиночитаемый контракт: [OpenAPI 3.0.3](api/openapi.json). Его можно импортировать в Postman или Swagger Editor. Это контракт Android-потребителя, составленный по его DTO и исходникам сервера; старый marketplace и все принимаемые им варианты не описываются. Отметка «реализовано» означает наличие обработчика и бизнес-логики в исходниках, а не проверку запущенного сервера в рамках этой задачи.

## 1. Общие правила

| Параметр | Контракт |
| --- | --- |
| Корень эмулятора | `http://10.0.2.2:8080/` |
| Корень телефона | `http://<LAN-IP-компьютера>:8080/`, HTTP только для debug |
| Production | Настраиваемый HTTPS-адрес |
| Запросы/ответы | UTF-8 JSON, camelCase; фото — multipart/binary |
| Авторизация | `Authorization: Bearer <accessToken>` |
| Роли приложения | `CUSTOMER`, `ADMIN`; `SELLER` существует только для совместимости marketplace |
| ID пользователей/тортов | Ненулевой UUID в строке, Kotlin `String` |
| ID заказа | Положительный `int64`, Kotlin `Long` |
| Деньги | Целые рубли RUB, `int64` / Kotlin `Long`, без float и без умножения на 100 |
| Вес | `Double`: `1`, `1.5`, `2` кг |
| Остаток/количество позиции | `Int`; stock — экземпляры, не килограммы |
| Дата пользователя | `User.createdAt`: строка RFC3339 |
| Дата заказа | `Order.createdAt`: Unix epoch **в миллисекундах** |
| Дата получения | Новый `dateTime`: RFC3339 с явным смещением, часы по Europe/Moscow; старые строки читаются без преобразования |
| Необязательные строки | Обычно `""`, а не `null`; отсутствующее поле PATCH означает «не менять» |
| Списки | Обычный JSON-массив, пустой результат `[]`; не `{items,total}` |
| Пагинация | `limit=1..500`, по умолчанию 100; `offset=0..10000000` |
| Завершение загрузки страниц | Получено меньше `limit` записей; Android запрашивает по 500 |
| Неизвестные поля запроса | `400`, сервер использует `DisallowUnknownFields` |

Обычные успешные JSON-ответы могут расширяться новыми полями; Android их игнорирует. Добавление неизвестного значения в enum требует согласованного изменения клиента. Ограничения длины строк сервера считаются в байтах UTF-8; `x-max-utf8-bytes` в OpenAPI дополняет стандартный `maxLength`, который сам по себе не проверяет размер UTF-8.

Не использовать `/api/v1/cakes`, `/api/v1/orders`, `/api/v1/seller/*` для этого приложения: это другой marketplace-контракт с `title`, UUID заказов и статусами `ACCEPTED/REJECTED`.

## 2. Нужные маршруты

Все перечисленные операции реализованы в текущих исходниках backend.

### Авторизация и профиль

| Метод и путь | Тело запроса | Успех | Доступ |
| --- | --- | --- | --- |
| `POST /api/v1/auth/register` | `RegisterRequest` | `201 AuthResponse` | Публичный |
| `POST /api/v1/auth/login` | `LoginRequest` | `200 AuthResponse` | Публичный |
| `GET /api/v1/me` | — | `200 User` | Любой авторизованный |
| `PATCH /api/v1/me` | `ProfilePatch` | `200 User` | Любой авторизованный |

### Каталог и условия магазина

| Метод и путь | Параметры | Успех | Доступ |
| --- | --- | --- | --- |
| `GET /api/v1/shop/cakes` | `q, category, tag, onPromo, sort, limit, offset` | `200 Cake[]` | Публичный |
| `GET /api/v1/shop/cakes/{cakeId}` | UUID торта | `200 Cake` | Публичный |
| `GET /api/v1/shop/settings` | — | `200 BusinessSettings` | Публичный |

Фильтры каталога:

- `q`: поиск по английским/русским названиям и описаниям без учёта регистра, до 500 байт UTF-8.
- `category`: одно из `WEDDING`, `BIRTHDAY`, `USUAL`.
- `tag`: одно из `CHOCOLATE`, `FRUIT`, `BESTSELLER`.
- `onPromo=true`: только карточки с флагом акции. `false` или отсутствие параметра означает все карточки.
- `sort=price_asc|price_desc`: сортировка по `pricePerKg`; без параметра новые карточки первыми.

Сервер возвращает и недоступные, и закончившиеся карточки. Удалённые карточки в каталог не входят. Сейчас Android загружает весь каталог страницами, а поиск/категории/сортировку применяет локально к серверным карточкам. Поддержка query-фильтров уже есть на сервере.

### Заказы покупателя

| Метод и путь | Запрос | Успех | Доступ |
| --- | --- | --- | --- |
| `POST /api/v1/shop/orders/quote` | `QuoteRequest` | `200 Quote`, 15 минут | CUSTOMER |
| `POST /api/v1/shop/orders` | `CheckoutRequest` с `quoteId` + `Idempotency-Key` | `201 Order`, включая повтор | CUSTOMER |
| `GET /api/v1/shop/orders/my` | `status, from, to, limit, offset` | `200 Order[]` | CUSTOMER, только свои |
| `GET /api/v1/shop/orders/{orderId}` | Числовой ID | `200 Order` | CUSTOMER, только свой |

`from` включительно, `to` исключительно, оба — epoch ms. 0/отсутствие означает отсутствие соответствующей границы; при заданном `to` требуется `to > from`. Сортировка заказов — `createdAt DESC, id DESC`. Пользователь определяется по JWT. Фильтрация общего списка по телефону недопустима. Чужой заказ скрывается ответом `404`.

### Админские операции

Префикс всех путей в таблице: `/api/v1/shop/admin`. Требуется серверная роль `ADMIN`.

| Метод и путь после префикса | Запрос | Успех |
| --- | --- | --- |
| `GET /cakes` | Фильтры каталога и пагинация | `200 Cake[]` |
| `GET /cakes/{cakeId}` | UUID | `200 Cake` |
| `POST /cakes` | `CakeWrite`, без ID, + `Idempotency-Key` | `201 Cake`, включая повтор |
| `PUT /cakes/{cakeId}` | Полный `CakeWrite` | `200 Cake` |
| `PATCH /cakes/{cakeId}` | `CakePatch`: available/onPromo/stock | `200 Cake` |
| `DELETE /cakes/{cakeId}` | — | `204`, без тела |
| `POST /images` | multipart `file` | `201 ImageUploadResponse` |
| `GET /settings` | — | `200 BusinessSettings` |
| `PUT /settings` | Полный `BusinessSettingsWrite` | `200 BusinessSettings` |
| `GET /orders` | Фильтры заказов и пагинация | `200 Order[]` |
| `GET /orders/{orderId}` | Числовой ID | `200 Order` |
| `PATCH /orders/{orderId}/status` | `StatusPatch` | `200 Order` |
| `GET /customers` | `limit, offset` | `200 CustomerSummary[]` |
| `GET /analytics` | — | `200 Analytics` |

Доступность, акция и явное изменение остатка — PATCH, например `{"available":false}`, `{"onPromo":true}`, `{"stock":15}`. Остальные поля остаются актуальными на сервере. PUT заменяет также явно переданный остаток; отправлять устаревшую полную карточку для одного переключателя нельзя. Переключение available не пополняет stock.

Сейчас Android читает бизнес-настройки через публичный GET, а admin-детали заказов/тортов может брать из загруженных списков. Отдельные admin GET остаются частью серверного контракта, но не все вызываются текущими экранами.

### Изображения и служебная проверка

| Метод и путь | Успех | Доступ |
| --- | --- | --- |
| `GET /uploads/{filename}` | Бинарный JPEG/PNG | Публичный |
| `GET /health` | `200 {"status":"ok"}` | Публичный, диагностика HTTP |

## 3. Какие модели хранить на сервере

| Сущность | Основные данные и связи |
| --- | --- |
| `User` | UUID, name, уникальный нормализованный email, phone, passwordHash, role, createdAt. PasswordHash не входит ни в один ответ API. |
| `Cake` | UUID и все поля карточки ниже; служебно deleted и createdAt. deleted обеспечивает мягкое удаление и сохранение истории. |
| `BusinessSettings` | Один набор настроек кондитерской; не хранить здесь язык/тему устройства и профиль клиента. |
| `Order` | int64 ID, customerId → User, snapshot контактов/доставки/даты/пожеланий, суммы, status, createdAt. |
| `OrderItem` | orderId, position, cakeId → Cake, snapshot названий, цены и saleUnit, weightKg, quantity. Старые saleUnit — NULL без определения по текущей карточке. Ключ текущей таблицы — (orderId, position). |
| Quote | UUID, CUSTOMER ID, hash полного тела, сохранённые позиции/суммы и expiresAt; срок 15 минут, без резерва stock. |
| Метаданные идемпотентности | Заказы: customerId/key/hash в shop_orders, прежние хеши сохранены. Создания товара: actorId/operation/key/hash/исходный ответ в shop_idempotency_results. |

`CustomerSummary` и `Analytics` — расчётные модели ответов, а не отдельные аккаунты/таблицы, которые нужно вручную синхронизировать. Фото сейчас хранятся как файлы, в Cake записывается URL; отдельная таблица media для работы текущего приложения не требуется.

На Android остаются `CartItem`, избранное, недавние просмотры/поиски, язык, тема и безопасно сохранённая сессия. Для них серверные CRUD-ручки в текущем объёме не нужны.

## 4. DTO авторизации и профиля

`RegisterRequest`:

```json
{
  "name": "Анна Соколова",
  "email": "anna@example.com",
  "password": "<user-password>",
  "phone": "+7 999 123-45-67",
  "role": "CUSTOMER"
}
```

Обязательны name, email, password. Email нормализуется в нижний регистр; пароль не обрезается. Минимум 8 Unicode-символов, максимум 72 байта UTF-8. Телефон — 10–15 ASCII-цифр с допустимым форматированием `+()- .`; backend допускает отсутствие телефона при регистрации, но Android всегда передаёт его. Android регистрирует только CUSTOMER. Публичный ADMIN запрещён, он создаётся серверным CLI.

`LoginRequest`:

```json
{
  "email": "anna@example.com",
  "password": "<user-password>"
}
```

`AuthResponse`: регистрация 201, вход 200.

```json
{
  "accessToken": "<access-token>",
  "user": {
    "id": "22222222-2222-4222-8222-222222222222",
    "name": "Анна Соколова",
    "email": "anna@example.com",
    "phone": "+7 999 123-45-67",
    "role": "CUSTOMER",
    "createdAt": "2026-12-01T10:00:00Z"
  }
}
```

`GET /me` возвращает сам объект User, без `{user:...}`. `PATCH /me` принимает непустое подмножество `name`, `email`, `phone`; возвращает обновлённый User. Отсутствующее поле не меняется. Роль и пароль этим маршрутом менять нельзя. Пустая строка телефона в PATCH не поддерживается; для старого аккаунта без номера поле можно не передавать.

Access token по умолчанию действует 15 минут, TTL настраивается сервером. При 401 защищённого запроса клиент очищает сессию/приватные данные и предлагает вход. Ошибка 401 на `/auth/login` означает неверные данные формы. Refresh и серверного logout сейчас нет. Кнопка выбора роли не изменяет прав; SELLER не получает права ADMIN.

## 5. Карточка Cake и настройки

`Cake`:

```json
{
  "id": "11111111-1111-4111-8111-111111111111",
  "nameEn": "Honey Cake",
  "nameRu": "Медовик",
  "category": "BIRTHDAY",
  "pricePerKg": 3300,
  "imageKey": "cake_1birth",
  "imageUrl": "",
  "descEn": "Honey sponge and cream",
  "descRu": "Медовые коржи и крем",
  "tags": [
    "BESTSELLER"
  ],
  "isPerPiece": false,
  "available": true,
  "stock": 10,
  "onPromo": true
}
```

POST/PUT передают те же поля без `id`. POST теперь требует `Idempotency-Key`: одинаковая попытка ADMIN возвращает исходный Cake с 201, в том числе после редактирования/удаления; другое тело с тем же ключом — 409 IDEMPOTENCY_CONFLICT. Товар и результат записываются атомарно. Клиент формирует полный объект явно, включая нули, false и пустые массивы. У текущего Go decoder пропуск числового/boolean поля превращается в 0/false; значения по умолчанию таблицы не исправляют пропущенное поле HTTP-запроса.

| Поля | Тип и ограничения |
| --- | --- |
| nameEn, nameRu | Непустые названия, до 500 байт UTF-8 каждое |
| descEn, descRu | Строки, до 20000 байт каждая; пустые допустимы |
| category | WEDDING / BIRTHDAY / USUAL |
| tags | Массив из 0–3 уникальных CHOCOLATE / FRUIT / BESTSELLER |
| pricePerKg | Целые RUB, 1–1000000; за штуку при isPerPiece=true |
| isPerPiece | Boolean; определяет единицу цены |
| available | Boolean; ручная доступность |
| stock | Int, редактируемое значение 0–1000000, число экземпляров |
| onPromo | Boolean; участвует в скидке при включённой общей акции |
| imageKey | До 100 ASCII-символов `[a-zA-Z0-9_-]`, либо пустая строка |
| imageUrl | Пустая строка, абсолютный HTTP(S) URL без credentials или `/uploads/<UUID>.jpg|png` |

`imageUrl` имеет приоритет над `imageKey`. Относительный путь разрешается от корня сервера; локального `imagePath` в API нет. Без URL/известного drawable показывается placeholder. Торт можно оформить только при `available && stock > 0`.

`BusinessSettings` / полная запись `BusinessSettingsWrite`:

```json
{
  "promoEnabled": true,
  "discountPercent": 15,
  "deliveryFee": 300,
  "freeDeliveryFrom": 7000,
  "openTime": "09:00",
  "closeTime": "21:00",
  "contactPhone": "+7 (495) 123-45-67"
}
```

discountPercent — 0–100; deliveryFee — 0–1000000 RUB; freeDeliveryFrom — 0–1000000000 RUB. Часы в HH:mm, начало раньше окончания, ночной интервал не поддерживается. Контактный телефон подчиняется общей проверке 10–15 цифр. Настройки не содержат локальных isEnglish/darkMode и userName/userPhone/userEmail.

## 6. Quote, оформление и модель Order

Для нового заказа сначала вызвать `POST /api/v1/shop/orders/quote` с JWT CUSTOMER. Тело — контакты и будущий заказ; цены и суммы клиент не передаёт:

```json
{
  "customerName": "Анна Соколова", "phone": "+7 999 123-45-67", "isDelivery": true,
  "address": "Москва, ул. Тверская, 12", "dateTime": "2026-12-04T12:00:00+03:00",
  "specialRequest": "С днём рождения",
  "items": [{"cakeId": "11111111-1111-4111-8111-111111111111", "weightKg": 1.5, "quantity": 1}]
}
```

Обязательны customerName, phone, isDelivery, dateTime, items; address обязателен при доставке. Имя до 500 байт, адрес до 2000, дата до 200, пожелания до 5000; позиций 1–100, количество 1–100, вес 1/1.5/2. Для штучного товара отправлять weightKg=1. Дата новых запросов — строгий RFC3339 с явным offset (Z допустим), строго в будущем и в текущем интервале `[openTime, closeTime)` по Europe/Moscow. Новые заказы возвращают нормализованную московскую строку, старые — исходный текст без преобразования.

Ответ quote:

```json
{
  "quoteId": "55555555-5555-4555-8555-555555555555", "expiresAt": "2026-12-03T10:15:00Z",
  "items": [{"cakeId": "11111111-1111-4111-8111-111111111111", "name": "Honey Cake", "nameRu": "Медовик", "weightKg": 1.5, "quantity": 1, "unitPrice": 4950, "saleUnit": "KG"}],
  "subtotal": 4950, "deliveryFee": 300, "discount": 743, "total": 4507
}
```

quoteId — UUID, expiresAt — RFC3339 UTC, срок **15 минут**. Quote привязан к CUSTOMER и всем полям/порядку позиций заказа. Не создаёт заказ, не изменяет и не резервирует stock/цену/слот. Каждый новый расчёт может вернуть другой quoteId.

После показа и подтверждения суммы вызвать `POST /api/v1/shop/orders` с тем же телом плюс `quoteId: string(UUID)` и обязательным `Idempotency-Key`. Под блокировками сервер заново проверяет дату, срок quote, stock и общий расчёт. Сохранить другую сумму незаметно нельзя: изменение эффективных позиций/названий/единиц/сумм — 409 QUOTE_CHANGED. Просроченный — 409 QUOTE_EXPIRED, изменённое тело — 409 QUOTE_MISMATCH, чужой/отсутствующий — 404 QUOTE_NOT_FOUND. После отказа получить новый quote и подтверждение пользователя.

Ответ `201 Order`:

```json
{
  "id": 1042, "customerName": "Анна Соколова", "phone": "+7 999 123-45-67", "isDelivery": true,
  "address": "Москва, ул. Тверская, 12", "dateTime": "2026-12-04T12:00:00+03:00", "specialRequest": "С днём рождения",
  "items": [{"cakeId": "11111111-1111-4111-8111-111111111111", "name": "Honey Cake", "nameRu": "Медовик", "weightKg": 1.5, "quantity": 1, "unitPrice": 4950, "saleUnit": "KG"}],
  "subtotal": 4950, "deliveryFee": 300, "discount": 743, "total": 4507, "status": "NEW", "createdAt": 1796292000000
}
```

`items[].saleUnit` присутствует во всех личных/admin ответах: KG или PIECE для новых заказов, **null** для старой недостоверной единицы. Не выводить единицу по текущей карточке или весу 1. При null показать нейтральное количество; старый dateTime показать исходным текстом. Оба названия, единица и unitPrice читаются только из сохранённого снимка и не меняются при PUT/DELETE торта. unitPrice — стоимость выбранного веса/штуки одного экземпляра, сумма строки = unitPrice × quantity.

Расчёт общий для quote и оформления: цена веса округляется до целого RUB, 0.5 вверх; скидка так же округляется и применяется только к onPromo при promoEnabled. Доставка бесплатна при самовывозе или subtotal >= freeDeliveryFrom **до скидки**. При 7000 и скидке 15% доставка 0, total 5950. Суммарный demand cakeId по всем строкам проверяется в экземплярах, независимо от веса. Заказ и списание stock атомарны.

### Идемпотентность и совместимость

Сохранять аккаунт, ключ и полное тело до POST. При таймауте/потере ответа/500 повторять прежний ключ и тело, включая quoteId. Ранее успешный заказ разрешается **до проверки quote/даты/stock** и возвращает 201 с тем же ID, снимком, суммами и текущим статусом даже после истечения quote. Тот же ключ с другим телом — 409 IDEMPOTENCY_CONFLICT. Ключ другого CUSTOMER независим.

Сохранённые старые успешные запросы без quoteId со свободным dateTime повторяются в исходном виде; прежняя сериализация/хеш сохранены. **Новые** запросы без quoteId получают 400 QUOTE_REQUIRED. Не добавлять quoteId к уже сохранённому старому запросу. Новый ключ с тем же действующим quote создаёт новый заказ при достаточном stock, поэтому его нельзя генерировать автоматически после неопределённого исхода.

Полные JSON-типы, коды, расписание, миграции и правила повторов: [ANDROID_QA_FIXES_CONTRACT.md](ANDROID_QA_FIXES_CONTRACT.md).

### Статусы и переходы

| Текущий статус | Доставка | Самовывоз |
| --- | --- | --- |
| NEW | PREPARING или CANCELLED | PREPARING или CANCELLED |
| PREPARING | OUT_FOR_DELIVERY или CANCELLED | COMPLETED или CANCELLED |
| OUT_FOR_DELIVERY | COMPLETED или CANCELLED | Не используется |
| COMPLETED | Завершён, другой переход запрещён | Завершён, другой переход запрещён |
| CANCELLED | Завершён, другой переход запрещён | Завершён, другой переход запрещён |

Тело смены: `{"status":"PREPARING"}`. Повтор того же статуса идемпотентен и возвращает 200. Неизвестное значение enum — 400, запрещённый переход — 409. Отмена возвращает stock один раз на сервере, не включает вручную выключенную карточку и не отменяет её удаление. Клиент не возвращает остатки самостоятельно.

## 7. Фотографии администратора

1. `POST /api/v1/shop/admin/images`, Bearer ADMIN, `multipart/form-data`, поле **file**.
2. JPEG/PNG до 5242880 байт и 25000000 пикселей. Проверяется содержимое файла, не только его расширение.
3. Ответ `201`:

```json
{
  "imageUrl": "/uploads/33333333-3333-4333-8333-333333333333.jpg"
}
```

4. Передать этот imageUrl в POST/PUT торта. При отказе загрузки не сохранять локальный путь вместо URL.
5. Другие клиенты получают картинку публичным GET по тому же `/uploads/...`.

HEIC/WebP сервер не принимает. Очистка неиспользуемых фото и атомарная операция «фото + карточка» сейчас не реализованы.

## 8. Клиенты и аналитика

`CustomerSummary[]`:

```json
[
  {
    "id": "22222222-2222-4222-8222-222222222222",
    "name": "Анна Соколова",
    "phone": "+7 999 123-45-67",
    "ordersCount": 1,
    "totalSpent": 4507
  }
]
```

Это зарегистрированные CUSTOMER, включая пользователей без заказов. ordersCount учитывает отменённые, totalSpent — сумму total только неотменённых заказов. Телефон не является ID и может быть пустым/совпадать у разных пользователей.

`Analytics`:

```json
{
  "todayRevenue": 4507,
  "weekRevenue": 4507,
  "ordersByStatus": {
    "NEW": 1,
    "PREPARING": 0,
    "OUT_FOR_DELIVERY": 0,
    "COMPLETED": 0,
    "CANCELLED": 0
  },
  "revenueLast7Days": [
    {
      "date": "2026-11-25",
      "revenue": 0
    },
    {
      "date": "2026-11-26",
      "revenue": 0
    },
    {
      "date": "2026-11-27",
      "revenue": 0
    },
    {
      "date": "2026-11-28",
      "revenue": 0
    },
    {
      "date": "2026-11-29",
      "revenue": 0
    },
    {
      "date": "2026-11-30",
      "revenue": 0
    },
    {
      "date": "2026-12-01",
      "revenue": 4507
    }
  ],
  "bestSellers": [
    {
      "cakeId": "11111111-1111-4111-8111-111111111111",
      "nameEn": "Honey Cake",
      "nameRu": "Медовик",
      "quantity": 1
    }
  ],
  "lowStockCount": 0,
  "customersCount": 1
}
```

revenueLast7Days содержит ровно 7 дней, старые первыми, включая сегодня, по Europe/Moscow. Выручка — стоимость всех неотменённых заказов с доставкой, включая ещё не выполненные; это не подтверждённые платежи. ordersByStatus — все 5 статусов за всё время. bestSellers — до 5 лидеров по числу экземпляров за всё время, без CANCELLED. Названия берутся из snapshot заказов. lowStockCount — доступные неудалённые карточки со stock 1–3. customersCount — все CUSTOMER.

Все серверные агрегаты и счётчики имеют int64. В Android часть счётчиков пока Int: ordersCount, quantity хитов, счётчики статусов/клиентов. При больших объёмах их нужно перевести в Long; деньги и ID заказов уже Long. lowStockCount сервер возвращает, текущий AnalyticsDto его пока игнорирует; список предупреждений по остаткам строится из карточек.

## 9. Формат ошибок

```json
{"message":"cake is unavailable or insufficient stock","code":"OUT_OF_STOCK"}
```

Для даты HTTP 400 возвращает code VALIDATION_ERROR и `fieldErrors:[{field,code,message}]`; field = dateTime, код поля — INVALID_DATETIME / DATETIME_NOT_FUTURE / OUTSIDE_BUSINESS_HOURS. Некорректный JSON — INVALID_REQUEST; общие бизнес-поля — INVALID_INPUT; ключ — INVALID_IDEMPOTENCY_KEY. Авторизация/роль — 401 UNAUTHORIZED / 403 FORBIDDEN, ресурс — 404 RESOURCE_NOT_FOUND. 413 PAYLOAD_TOO_LARGE — размер фото, 500 INTERNAL_ERROR — внутренняя ошибка.

Конфликты 409: OUT_OF_STOCK, IDEMPOTENCY_CONFLICT, QUOTE_MISMATCH, QUOTE_EXPIRED, QUOTE_CHANGED, INVALID_STATUS_TRANSITION, EMAIL_ALREADY_EXISTS. Новый заказ без quote — 400 QUOTE_REQUIRED; чужой/отсутствующий quote — 404 QUOTE_NOT_FOUND. Таблица действий клиента и все типы приведены в [контракте исправлений](ANDROID_QA_FIXES_CONTRACT.md#статусы-и-машинные-коды-ошибок).

Прежние message заказа сохранены: `cake is unavailable or insufficient stock`, `idempotency key already used for another checkout`, `request conflicts with the current resource state`. Клиенту следует использовать code с fallback для старого backend. Ответ прокси/транспорта может не иметь JSON; это не доказывает, что заказ не записался.

## 10. Границы реализации

Quote, saleUnit, стабильные коды и проверка даты реализованы. Не реализованы онлайн-оплата, push/FCM, refresh token/серверный logout, бронирование временных слотов, синхронизация избранного/корзины и публичное создание ADMIN. Для них нужен отдельный контракт.

Историческую неизвестную единицу восстановить достоверно нельзя. Quote не резервирует stock/цену; автоматической очистки quote и результатов идемпотентности пока нет. Новый Android должен использовать ключ создания товара и quote-подтверждение заказа; старые читатели и успешные сохранённые повторы поддерживаются.

## 11. Источники, миграции и проверка

Источники: `internal/adapters/inbound/http`, `internal/domain/shop`, `internal/application/shop`, PostgreSQL shop-репозитории. После базовой shop-миграции последовательно применяются `202612030001_add_cake_idempotency.sql`, `202612030002_add_order_sale_unit.sql`, `202612030003_add_order_quotes.sql`. Они добавляют таблицы/nullable поля, без backfill единиц, преобразования дат и удаления аккаунтов/заказов. Порядок выпуска описан в [контракте исправлений](ANDROID_QA_FIXES_CONTRACT.md#миграции-развёртывание-совместимость).

```sh
postman spec lint docs/api/openapi.json --issueType syntax --no-report-events -o json
go test -race ./...
bash scripts/test-integration.sh -count=1
go vet ./...
go build ./...
```

Интеграционный скрипт создаёт отдельный одноразовый PostgreSQL 16 со случайным локальным портом; каждый fixture создаёт свою БД. Все 27 операций OpenAPI покрыты HTTP-проверками. Итоги фактического прогона: [backend QA results](qa/backend-2026-12-03/RESULTS.md). Код Android не менялся.
