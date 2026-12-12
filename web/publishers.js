async function listPublishers() {
    if (currentAPI === "rest") return catalogRest("/publishers");
    return (await graphql("{ publishers { id name } }")).publishers;
}

async function savePublisher(id, name) {
    if (currentAPI === "rest") {
        return catalogRest(id ? "/publishers/" + id : "/publishers", id ? "PUT" : "POST", { name });
    }
    if (id) return graphql("mutation($id:ID!,$name:String!){ updatePublisher(id:$id,name:$name){ id } }",
        { id: String(id), name }, true);
    return graphql("mutation($name:String!){ createPublisher(name:$name){ id } }", { name }, true);
}

async function deletePublisher(id) {
    if (currentAPI === "rest") return catalogRest("/publishers/" + id, "DELETE");
    return graphql("mutation($id:ID!){ deletePublisher(id:$id) }", { id: String(id) }, true);
}

async function assignPublisher(bookId, id) {
    if (currentAPI === "rest") {
        const path = "/books/" + bookId + "/publisher";
        return id ? catalogRest(path, "PUT", { publisher_id: Number(id) }) : catalogRest(path, "DELETE");
    }
    if (!id) return graphql("mutation($book:ID!){ clearBookPublisher(bookId:$book) }",
        { book: String(bookId) }, true);
    return graphql("mutation($book:ID!,$id:ID!){ setBookPublisher(bookId:$book,publisherId:$id) }",
        { book: String(bookId), id }, true);
}

async function publisherAction(button, action) {
    button.disabled = true;
    try {
        await action();
        setMessage("Изменения сохранены.", "success");
        await loadBooks();
    } catch (error) {
        setMessage(error.message === "conflict" || error.message === "publisher is referenced by a book"
            ? "Издательство указано у одной или нескольких книг. Сначала снимите связь." : error.message, "error");
    } finally {
        button.disabled = false;
    }
}

const newPublisherForm = document.getElementById("newPublisher");
newPublisherForm.addEventListener("submit", event => {
    event.preventDefault();
    const name = newPublisherForm.elements.namedItem("name");
    publisherAction(newPublisherForm.querySelector("button"), async () => {
        await savePublisher(null, name.value);
        name.value = "";
    });
});

function clearPublisherAdmin() {
    booksElement.replaceChildren();
    document.getElementById("publishers").replaceChildren();
    newPublisherForm.reset();
}

function renderPublisherAdmin(publishers) {
    const list = document.getElementById("publishers");
    list.replaceChildren();
    if (!isAdmin()) return;
    for (const publisher of publishers) {
        const form = document.createElement("form");
        form.className = "row";
        const input = document.createElement("input");
        input.required = true;
        input.value = publisher.name;
        input.setAttribute("aria-label", "Название издательства " + publisher.id);
        const rename = document.createElement("button");
        rename.textContent = "Переименовать";
        form.onsubmit = event => {
            event.preventDefault();
            publisherAction(rename, () => savePublisher(publisher.id, input.value));
        };
        const remove = document.createElement("button");
        remove.type = "button";
        remove.textContent = "Удалить издательство";
        remove.onclick = () => {
            if (confirm("Удалить издательство «" + publisher.name + "»?")) {
                publisherAction(remove, () => deletePublisher(publisher.id));
            }
        };
        form.append(input, rename, remove);
        list.append(form);
    }
}

function publisherCell(book, publishers) {
    const cell = document.createElement("td");
    const id = String(book.publisher_id ?? "");
    if (!isAdmin()) {
        cell.textContent = publishers.find(p => String(p.id) === id)?.name ?? "—";
        return cell;
    }
    const select = document.createElement("select");
    select.setAttribute("aria-label", "Издательство книги «" + book.title + "»");
    select.add(new Option("Не указано", ""));
    for (const p of publishers) select.add(new Option(p.name, String(p.id)));
    select.value = id;
    const save = document.createElement("button");
    save.textContent = "Сохранить издательство";
    save.disabled = true;
    select.onchange = () => { save.disabled = select.value === id; };
    save.onclick = () => publisherAction(save, () => assignPublisher(book.id, select.value));
    cell.append(select, save);
    return cell;
}
