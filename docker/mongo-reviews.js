{
    const catalog = db.getSiblingDB("book_catalog");
    const numericID = { bsonType: ["long", "int"] };
    const validator = { $jsonSchema: {
        bsonType: "object",
        required: ["id", "user_id", "book_id", "rating", "text"],
        properties: {
            id: numericID, user_id: numericID, book_id: numericID,
            rating: { bsonType: ["int", "long"], minimum: 1, maximum: 5 },
            text: { bsonType: "string", pattern: "\\S" }
        }
    }};
    const exists = catalog.getCollectionInfos({ name: "reviews" }).length > 0;
    const result = catalog.runCommand(exists ? {collMod: "reviews", validator} : {create: "reviews", validator});
    if (result.ok !== 1) throw new Error(result.errmsg);
    catalog.reviews.createIndex({id: 1}, {unique: true});
    catalog.reviews.createIndex({user_id: 1, book_id: 1}, {unique: true});
    catalog.reviews.createIndex({book_id: 1});
}
