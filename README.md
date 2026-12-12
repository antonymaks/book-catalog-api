# Book Catalog API

Учебный проект книжного каталога на Go.

Основная цель проекта — реализовать одинаковую функциональность с использованием REST и GraphQL, а также PostgreSQL и MongoDB. Это позволяет сравнивать разные варианты API и хранения данных на одной предметной области.

## Стек

- Go
- REST API
- GraphQL (gqlgen)
- PostgreSQL
- MongoDB
- Docker / Docker Compose
- JWT
- HTML, CSS, JavaScript

## Функционал

В проекте реализованы:

- получение, поиск и фильтрация книг;
- CRUD книг и авторов;
- REST и GraphQL API;
- работа с PostgreSQL и MongoDB;
- регистрация и авторизация пользователей;
- JWT-аутентификация;
- роли `user` и `admin`;
- персональный список чтения;
- административные операции для книг и авторов;
- простой web-интерфейс для проверки работы приложения.

Для обеих баз данных используется один набор из 100 книг.

Проект можно запускать в четырех конфигурациях:

- REST + PostgreSQL;
- GraphQL + PostgreSQL;
- REST + MongoDB;
- GraphQL + MongoDB.

## Запуск

Для запуска необходим Docker.

Клонировать репозиторий:

```bash
git clone https://github.com/antonymaks/book-catalog-api.git
cd book-catalog-api
```

Запустить проект:

```bash
docker compose up --build
```

При первом запуске Docker создаст PostgreSQL и MongoDB, загрузит тестовые данные и запустит два экземпляра приложения.

На новом томе PostgreSQL схемы издательств и отзывов создаются автоматически. Для тома
от предыдущей версии примените только отсутствующие миграции по порядку. Если таблица `publishers` уже существует, начните с `004_reviews.sql`.

```bash
docker compose up -d --wait postgres
docker compose exec -T postgres psql -v ON_ERROR_STOP=1 -U book_user -d book_catalog < migrations/003_publishers.sql
docker compose exec -T postgres psql -v ON_ERROR_STOP=1 -U book_user -d book_catalog < migrations/004_reviews.sql
```

На новом томе MongoDB коллекции `publishers`, `reviews` и индексы создаются автоматически.
Для существующего тома примените оба скрипта перед запуском обновлённого приложения:

```bash
docker compose up -d --wait mongodb
docker compose exec -T mongodb mongosh --quiet --username book_user --password book_password --authenticationDatabase admin --file /dev/stdin < docker/mongo-publishers.js
docker compose exec -T mongodb mongosh --quiet --username book_user --password book_password --authenticationDatabase admin --file /dev/stdin < docker/mongo-reviews.js
```

Отсутствующее поле `publisher_id` означает, что издательство книги пока неизвестно.
В конфигурации Compose один процесс приложения пишет в MongoDB. При работе через его
репозитории присвоение ссылки и удаление издательства согласованы между собой:
связанное издательство можно удалить только после снятия всех ссылок.
Прямые записи через `mongosh` обходят эту проверку связей.

После запуска доступны:

```text
PostgreSQL: http://localhost:8080
MongoDB:    http://localhost:8081
```

GraphQL:

```text
http://localhost:8080/graphql
http://localhost:8081/graphql
```

GraphQL Playground:

```text
http://localhost:8080/playground
http://localhost:8081/playground
```

Тестовый администратор:

```text
Логин: admin
Пароль: admin123
```

Остановка проекта:

```bash
docker compose down
```

Для полного удаления контейнеров вместе с данными:

```bash
docker compose down -v
```

## Проверка исходного каталога перед расширением

При запуске на пустых томах штатные импортёры загружают книги и авторов из
`data/prepared/books.csv`. Повторный запуск с тем же каталогом сохраняет
пользователей и списки чтения. При расхождении каталога с CSV импортёр
завершается с ошибкой. Для авторизации после переключения БД нужен токен
выбранного экземпляра. Читать и менять личный список может его владелец.

Для функциональной проверки нужны Python 3 и Docker Compose с поддержкой
`!override`. Выполнить из корня репозитория:

```bash
python3 tests/baseline.py
```

Сценарий создаёт отдельный Compose-проект с новыми томами и локальными
HTTP-портами. Он сверяет каталог с CSV, проверяет повторный импорт, создание
пользователей, авторов и книг при параллельных запросах, вложенное чтение,
удаление связей и выдачу следующего ID после перезапуска приложения.
В конце сценарий удаляет контейнеры, сеть и тома своего проекта.

Проверки обработчиков HTTP, прав и полей GraphQL можно запустить без Docker:

```bash
go test ./cmd/server ./graph/... ./internal/...
```

## Отзывы о книгах

В каталоге кнопка «Отзывы» открывает отзывы выбранной книги. Чтение публичное.
Вошедший пользователь может поставить книге целую оценку от 1 до 5 и оставить
непустой текст. Один пользователь может оставить один отзыв на книгу,
изменить оценку и текст своего отзыва или удалить его. Администратор также
может удалять чужие отзывы. Автор определяется по JWT.

| Операция | REST | GraphQL |
|---|---|---|
| Список | `GET /reviews?book_id=1&user_id=2` (оба фильтра необязательны) | `reviews(bookId: ID, userId: ID)` |
| По ID | `GET /reviews/{id}` | `review(id: ID!)` |
| Создать | `POST /reviews` с полями `book_id`, `rating`, `text` | `createReview(input: CreateReviewInput!)` |
| Изменить | `PUT /reviews/{id}` с полями `rating`, `text` | `updateReview(id: ID!, input: UpdateReviewInput!)` |
| Удалить | `DELETE /reviews/{id}` | `deleteReview(id: ID!)` |

Книга и пользователь с отзывами защищены от удаления. В PostgreSQL это
обеспечивают внешние ключи, в MongoDB — репозитории единственного процесса
записи в Compose. Новая таблица и коллекция отзывов изначально пусты.
Команда `python3 tests/baseline.py` создаёт временный каталог и проверяет
одинаковые сценарии отзывов в обеих базах через оба API.

Пример запроса GraphQL для проверки связей после записи:

```graphql
{
  user(id: "2") {
    reviews { rating text book { title author { name } publisher { name } } }
  }
}
```

## Администрирование издательств

Список `GET /publishers` и карточка `GET /publishers/{id}` доступны всем. Для
операций записи нужен JWT пользователя с ролью `admin`.

| Операция | REST | Мутация GraphQL |
|---|---|---|
| Создать | `POST /publishers` с полем `name` | `createPublisher(name: String!)` |
| Переименовать | `PUT /publishers/{id}` с полем `name` | `updatePublisher(id: ID!, name: String!)` |
| Удалить | `DELETE /publishers/{id}` | `deletePublisher(id: ID!)` |
| Назначить книге | `PUT /books/{id}/publisher` с полем `publisher_id` | `setBookPublisher(bookId: ID!, publisherId: ID!)` |
| Снять связь | `DELETE /books/{id}/publisher` | `clearBookPublisher(bookId: ID!)` |

В веб-интерфейсе администратор управляет названиями в разделе «Издательства».
Для назначения выберите издательство в строке книги и нажмите «Сохранить издательство».
Выбор «Не указано» снимает связь. Пока хотя бы одна книга ссылается на издательство,
удаление возвращает HTTP 409 в REST и ошибку `conflict` в GraphQL.
