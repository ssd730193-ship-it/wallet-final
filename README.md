# Кошелёк

Внутренний магазин мерча. При первом входе сотрудник получает 1000 монет. Их можно потратить на товары или перевести коллеге.

## Запуск

Нужен Docker с Compose. Из корня репозитория выполните

```sh
docker compose up -d --wait
```

Сервис доступен на `http://localhost:8080`. Запрос `GET /health` вернёт 200, если API видит PostgreSQL. Контейнер `migrate` после успешного запуска завершится с кодом 0. Он применяет SQL из [migrations](migrations) через библиотеку golang-migrate до запуска API.

Данные остаются в томе `pgdata` после `docker compose down`. Для пересборки после изменения кода или миграций используйте `docker compose up -d --build --wait`. Если порт 8080 занят, укажите, например, `WALLET_PORT=8081` в файле `.env`.

## Пример в PowerShell

Зарегистрируем двоих сотрудников, купим кружку за 20 монет и переведём ещё 100 коллеге.

```powershell
$api = 'http://localhost:8080/api'
$alice = Invoke-RestMethod "$api/auth" -Method Post -ContentType 'application/json' -Body '{"username":"alice","password":"demo-alice"}'
$bob = Invoke-RestMethod "$api/auth" -Method Post -ContentType 'application/json' -Body '{"username":"bob","password":"demo-bob"}'
$headers = @{ Authorization = "Bearer $($alice.token)" }

Invoke-RestMethod "$api/buy/cup" -Headers $headers
Invoke-RestMethod "$api/sendCoin" -Headers $headers -Method Post -ContentType 'application/json' -Body '{"toUser":"bob","amount":100}'
Invoke-RestMethod "$api/info" -Headers $headers | ConvertTo-Json -Depth 5
```

После первого запуска примера у `alice` останется 880 монет, у `bob` будет 1100. Повторный вход не пополняет кошелёк.

## API

| Метод | Путь | Результат |
| --- | --- | --- |
| POST | `/api/auth` | Принимает `username` и `password`, возвращает `token` |
| GET | `/api/info` | Баланс, товары с количеством, входящие и исходящие переводы |
| GET | `/api/buy/{item}` | Покупает одну единицу товара |
| POST | `/api/sendCoin` | Переводит целое число монет `amount` сотруднику `toUser` |

При первом входе сотрудник и кошелёк создаются одним запросом. Имя чувствительно к регистру, длина от 1 до 64 символов, без пробелов по краям. Пароль занимает от 1 до 72 байт. В базе хранятся хеш пароля bcrypt и SHA-256 случайного ключа доступа. Для остальных трёх методов нужен заголовок `Authorization: Bearer <token>`. Ключ действует сутки или до следующего входа.

Неверный пароль, отсутствующий или просроченный ключ дают 401. При нехватке монет, неизвестном товаре или получателе, переводе себе или сумме меньше единицы сервис вернёт 400. Успешные покупка и перевод возвращают 200 с пустым телом.

Названия товаров и цены заданы в [первой миграции](migrations/000001_shop.up.sql). Метод покупки использует GET по [схеме Авито](https://github.com/avito-tech/tech-internship/blob/main/Tech%20Internships/Backend/Backend-trainee-assignment-winter-2025/schema.json). Каждый повторный запрос оформляет ещё одну покупку.

## Параллельные списания

Если отдельно прочитать баланс и затем записать остаток, два запроса могут потратить одни и те же монеты. В [репозитории кошельков](internal/wallet/repo.go) проверка и списание выполняются одним запросом.

```sql
UPDATE wallets SET balance = balance - $1
WHERE user_id = $2 AND balance >= $1
```

При стандартном для PostgreSQL уровне изоляции Read Committed конкурирующий UPDATE дождётся освобождения строки и заново проверит условие на актуальной версии. Если не обновилась ни одна строка, монет недостаточно. Дополнительно в таблице задано ограничение `CHECK (balance >= 0)`.

Перед переводом обе строки блокируются через `ORDER BY user_id FOR UPDATE`. Поэтому встречные переводы A → B и B → A начинают с одного и того же кошелька и не ждут друг друга по кругу. Списание, зачисление и запись истории входят в одну транзакцию. При покупке так же связаны списание и изменение количества товара. Баланс, инвентарь и история читаются одним SQL-запросом из общего снимка данных.
