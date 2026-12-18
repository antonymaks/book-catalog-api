"""Acceptance checks for the study fixture on a disposable catalog."""
import csv
from collections import Counter


def check_study_dataset(base, request, graphql, directory):
    def rows(name):
        with (directory / name).open(encoding='utf-8', newline='') as src:
            return list(csv.DictReader(src))

    links = {(r['title'], r['author']): r['publisher'] or None
             for r in rows('book_publishers.csv')}
    expected = Counter((r['title'], r['author'], r['username'], int(r['rating']), r['text'])
                       for r in rows('reviews.csv'))
    users = {u['id']: u for u in request(base, '/users')}
    publishers = {p['id']: p['name'] for p in request(base, '/publishers')}
    books = {b['id']: b for b in request(base, '/books')}
    reviews = request(base, '/reviews')
    assert len(links) == 100 and len(publishers) == 10
    assert set(publishers.values()) == set(links.values()) - {None}
    assert sorted(Counter(v for v in links.values() if v).values()) == [9] * 10
    assert sum(v is None for v in links.values()) == 10
    reader_ids = {u['username']: uid for uid, u in users.items() if u['username'].startswith('study-reader-')}
    assert set(reader_ids) == {f'study-reader-{i:03d}' for i in range(1, 101)}
    assert all(users[uid]['role'] == 'user' for uid in reader_ids.values())
    assert {(b['title'], b['author']['name']): publishers[b['publisher_id']] if b.get('publisher_id') is not None else None
            for b in books.values()} == links
    actual = Counter((books[r['book_id']]['title'], books[r['book_id']]['author']['name'],
                      users[r['user_id']]['username'], r['rating'], r['text']) for r in reviews)
    assert actual == expected and len(reviews) == 200
    assert sorted(Counter(r['book_id'] for r in reviews).values()) == [4] * 50
    assert sorted(Counter(r['user_id'] for r in reviews).values()) == [2] * 100
    assert len({(r['user_id'], r['book_id']) for r in reviews}) == 200

    graph = graphql(base, '{ books { title author { name } publisher { name } } '
                          'reviews { rating text user { username } book { title author { name } } } }')
    assert {(b['title'], b['author']['name']): b['publisher']['name'] if b['publisher'] else None
            for b in graph['books']} == links
    assert Counter((r['book']['title'], r['book']['author']['name'], r['user']['username'],
                    r['rating'], r['text']) for r in graph['reviews']) == expected
    return publishers, reader_ids, {r['id']: r for r in reviews}
