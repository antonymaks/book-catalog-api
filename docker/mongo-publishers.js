// Safe to apply again to an existing book_catalog volume.
{
    const catalog = db.getSiblingDB("book_catalog");
    const validator = {
        $jsonSchema: {
            bsonType: "object",
            required: ["id", "name"],
            properties: {
                id: { bsonType: ["int", "long"] },
                name: { bsonType: "string", pattern: "\\S" }
            }
        }
    };
    const exists = catalog.getCollectionInfos({ name: "publishers" }).length > 0;
    const command = exists ? { collMod: "publishers", validator } : { create: "publishers", validator };
    const result = catalog.runCommand(command);
    if (result.ok !== 1) {
        throw new Error(result.errmsg);
    }
    catalog.publishers.createIndex({ id: 1 }, { unique: true });
    catalog.books.createIndex({ publisher_id: 1 }, { sparse: true });
}
