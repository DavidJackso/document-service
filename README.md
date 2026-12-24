# Document service

HTTP-сервис на Go для хранения файлов и JSON в SQLite. Поддерживает личные коллекции, общий доступ по логину и публичные документы. [Спецификация OpenAPI](docs/openapi.yaml).

## Запуск

В каталоге проекта выполните команды в Bash. Сохраните значение ADMIN_TOKEN для регистрации.

```sh
export ADMIN_TOKEN="$(openssl rand -hex 32)"
docker compose up --build -d
```

API доступен на http://localhost:8080/api/docs (без токена вернёт 401). Переменная PORT меняет порт хоста. Команда `docker compose down` останавливает сервис и сохраняет том базы данных.

Для локальной разработки нужны Go 1.26.5+, GCC и Make. Экспортируйте ADMIN_TOKEN и выполните `make run` в отдельном терминале. HTTP_ADDR и DB_PATH настраивают адрес и путь к SQLite при запуске без Docker. Пример значений в [.env.example](.env.example). Для проверки используйте `make check build`.

## Архитектура

- cmd/api собирает зависимости, открывает базу и обрабатывает сигналы завершения.
- internal/domain описывает документы и ошибки. internal/service задаёт интерфейсы хранилищ, проверяет входные данные и управляет сессиями.
- internal/repository реализует интерфейсы на SQLite. Миграции из migrations встроены в бинарник и применяются при запуске в одной транзакции.
- internal/handler разбирает HTTP-запросы и кеширует готовые ответы. internal/middleware проверяет сессию для чтения и удаления, перехватывает паники и пишет в лог шаблон маршрута без токенов. При загрузке токен приходит внутри meta.
- internal/cache допускает параллельное чтение. Запись ждёт завершения чтений, обновляет БД и удаляет записи владельца до допуска новых читателей. При большом числе записей эта блокировка ограничивает пропускную способность.

## Пример с curl и jq

После запуска Docker выполните в той же оболочке.

```sh
api=http://localhost:8080/api
curl -sS "$api/register" -d "token=$ADMIN_TOKEN" -d login=example1 --data-urlencode 'pswd=Example1!'
token=$(curl -sS "$api/auth" -d login=example1 --data-urlencode 'pswd=Example1!' | jq -r .response.token)
curl -sS "$api/docs" -F "meta={\"name\":\"note\",\"file\":false,\"token\":\"$token\"}" -F 'json={"text":"Hello"}'
curl -sS "$api/docs" -F "meta={\"name\":\"readme.md\",\"file\":true,\"mime\":\"text/plain\",\"grant\":[\"example2\"],\"token\":\"$token\"}" -F file=@README.md
curl -sS "$api/docs?token=$token"
id=$(curl -sS "$api/docs?token=$token&key=name&value=note&limit=1" | jq -r .data.docs[0].id)
curl -I "$api/docs/$id?token=$token"
curl -sS "$api/docs/$id?token=$token"
curl -sS -X DELETE "$api/docs/$id?token=$token"
curl -sS -X DELETE "$api/auth/$token"
```

## Принятые решения

- Регистрация и вход принимают URL-encoded формы. Пароли хешируются bcrypt, максимум 72 байта. Сессии живут до выхода или перезапуска процесса. База documents.db сохраняется на диске.
- Для чтения всегда нужен токен. public открывает документ всем вошедшим пользователям. grant перечисляет логины с доступом. Удалять может только владелец.
- Без login список содержит свои документы. С login возвращаются доступные документы указанного владельца. Точное совпадение по id, name, mime, created, file, public или членство в grant. Сортировка по имени и времени UTC по возрастанию. Без limit выводится весь список.
- Максимум 32 МиБ на файл и 34 МиБ на запрос. Если переданы и файл, и JSON, сохраняются оба, GET отдаёт файл. Для отсутствующего ID чтение возвращает 400. Удаление недоступного или отсутствующего документа возвращает 403.
- GET и HEAD используют общий LRU-кеш на 4096 записей и 64 МиБ ключей и тел ответов. Ключ учитывает пользователя. Сессия проверяется до обращения к кешу. Загрузка и удаление сбрасывают записи владельца для всех читателей. Запуск рассчитан на один процесс.
- Для внешнего доступа используйте HTTPS и исключите токены из журналов запросов.
