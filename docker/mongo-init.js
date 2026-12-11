db = db.getSiblingDB("book_catalog");

db.users.updateOne(
    { username: "admin" },
    {
        $set: {
            id: 1,
            username: "admin",
            password_hash: "$2a$10$/4CHfdiYCHGYiZbRYAih0.cMFYso/NaRLozi4l1txDDI1o1fXx7c6",
            role: "admin"
        }
    },
    { upsert: true }
);

db.users.createIndex(
    { id: 1 },
    { unique: true }
);

db.users.createIndex(
    { username: 1 },
    { unique: true }
);

db.authors.createIndex(
    { id: 1 },
    { unique: true }
);

db.books.createIndex(
    { id: 1 },
    { unique: true }
);

db.books.createIndex(
    { author_id: 1 }
);

db.reading_list.createIndex(
    {
        user_id: 1,
        book_id: 1
    },
    { unique: true }
);