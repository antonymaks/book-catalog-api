async function bookReviews(bookId) {
    if (currentAPI === "rest") return catalogRest("/reviews?book_id=" + bookId);
    const data = await graphql(
        "query($id:ID!){ reviews(bookId:$id){ id user_id:userId rating text } }",
        { id: String(bookId) }
    );
    return data.reviews;
}

async function saveReview(bookId, id, rating, text) {
    const input = { rating, text };
    if (currentAPI === "rest") {
        if (id) return catalogRest("/reviews/" + id, "PUT", input);
        return catalogRest("/reviews", "POST", { ...input, book_id: Number(bookId) });
    }
    if (id) return graphql(
        "mutation($id:ID!,$input:UpdateReviewInput!){ updateReview(id:$id,input:$input){ id } }",
        { id: String(id), input }, true
    );
    return graphql("mutation($input:CreateReviewInput!){ createReview(input:$input){ id } }",
        { input: { ...input, bookId: String(bookId) } }, true);
}

async function removeReview(id) {
    if (currentAPI === "rest") return catalogRest("/reviews/" + id, "DELETE");
    return graphql("mutation($id:ID!){ deleteReview(id:$id) }", { id: String(id) }, true);
}

function attachBookReviews(book, row, actions) {
    const toggle = document.createElement("button");
    toggle.textContent = "Отзывы";
    toggle.setAttribute("aria-expanded", "false");
    actions.append(toggle);
    const details = document.createElement("tr");
    details.hidden = true;
    const cell = details.insertCell();
    cell.colSpan = row.cells.length;
    row.after(details);

    async function render() {
        cell.textContent = "Загрузка отзывов…";
        try {
            const reviews = await bookReviews(book.id);
            cell.replaceChildren();
            if (!reviews.length) cell.textContent = "Отзывов пока нет.";
            for (const review of reviews) {
                const entry = document.createElement("p");
                entry.textContent = "Читатель " + review.user_id + " · " + review.rating + "/5 · " + review.text + " ";
                if (isAdmin() || String(currentUser?.id) === String(review.user_id)) {
                    const button = document.createElement("button");
                    button.textContent = "Удалить отзыв";
                    button.onclick = async () => {
                        button.disabled = true;
                        try {
                            await removeReview(review.id);
                            await render();
                        } catch (error) {
                            setMessage(error.message, "error");
                        } finally {
                            button.disabled = false;
                        }
                    };
                    entry.append(button);
                }
                cell.append(entry);
            }
            if (currentUser) {
                const own = reviews.find(r => String(r.user_id) === String(currentUser.id));
                const form = document.createElement("form");
                form.innerHTML = '<label>Оценка (1–5) <input name="rating" type="number" min="1" max="5" step="1" required></label>' +
                    '<label>Текст отзыва<textarea name="text" required></textarea></label><button type="submit"></button>';
                const { rating, text } = form.elements;
                rating.value = own?.rating ?? "";
                text.value = own?.text ?? "";
                const submit = form.querySelector("button");
                submit.textContent = own ? "Сохранить изменения отзыва" : "Добавить отзыв";
                form.onsubmit = async event => {
                    event.preventDefault();
                    if (!text.value.trim()) { setMessage("Введите текст отзыва.", "error"); return; }
                    submit.disabled = true;
                    try {
                        await saveReview(book.id, own?.id, Number(rating.value), text.value);
                        await render();
                    } catch (error) {
                        setMessage(error.message, "error");
                    } finally {
                        submit.disabled = false;
                    }
                };
                cell.append(form);
            }
        } catch (error) {
            cell.textContent = error.message;
        }
    }

    toggle.onclick = () => {
        details.hidden = !details.hidden;
        toggle.setAttribute("aria-expanded", String(!details.hidden));
        if (!details.hidden) render();
    };
}
