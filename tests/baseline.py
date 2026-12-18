"""Functional acceptance on a fresh Compose project. Run with python3 tests/baseline.py."""
import csv
import json
import subprocess
import time
import uuid
from collections import Counter
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
from urllib.error import HTTPError, URLError
from urllib.request import Request, urlopen
from reviews import check_reviews
from publishers import check_publishers
from study_dataset import check_study_dataset

ROOT = Path(__file__).resolve().parents[1]
FIELDS = 'id title description author { id name }'


def require(condition, message):
    if not condition:
        raise AssertionError(message)


def request(base, path, body=None, token=None, method=None):
    headers = {'Content-Type': 'application/json'}
    if token:
        headers['Authorization'] = 'Bearer ' + token
    data = None if body is None else json.dumps(body).encode()
    req = Request(base + path, data=data, headers=headers, method=method)
    with urlopen(req, timeout=30) as response:
        payload = response.read()
        return json.loads(payload) if payload else None


def graphql(base, query, variables=None, token=None):
    result = request(base, '/graphql', {'query': query, 'variables': variables or {}}, token)
    require(not result.get('errors'), f"GraphQL: {result.get('errors')}")
    return result['data']


def ready(compose, driver):
    address = compose('port', 'app-' + driver, '8080').strip()
    base = 'http://' + address
    for _ in range(60):
        try:
            if request(base, '/health') == {'status': 'ok', 'database': driver}:
                return base
        except (URLError, ConnectionError):
            pass
        time.sleep(0.5)
    raise RuntimeError(f'{driver} did not become ready')


def parallel_create(fn):
    with ThreadPoolExecutor(max_workers=20) as pool:
        return list(pool.map(fn, range(20)))


def expect_denial(base, path, status, token=None):
    try:
        request(base, path, token=token)
    except HTTPError as error:
        require(error.code == status, f'{path}: expected {status}, got {error.code}')
    else:
        raise AssertionError(f'{path}: expected HTTP {status}')


def normalized(book):
    return (int(book['id']), book['title'], book['description'],
            int(book['author']['id']), book['author']['name'])


def check(compose, driver, source):
    base = ready(compose, driver)
    original = sorted(map(normalized, request(base, '/books')))
    rows = Counter((title, author, description) for _, title, description, _, author in original)
    require(rows == source and len(request(base, '/authors')) == 71, 'catalog differs from CSV')
    initial = graphql(base, '{ books { ' + FIELDS + ' } }')['books']
    require(sorted(map(normalized, initial)) == original, 'REST and GraphQL catalogs differ')
    admin = request(base, '/auth/login', {'username': 'admin', 'password': 'admin123'})['token']
    require(request(base, '/auth/me', token=admin)['role'] == 'admin', 'admin login')
    require(len(request(base, '/users')) == 101, 'expected admin and 100 study readers')
    seed = check_study_dataset(base, request, graphql, ROOT / 'data/prepared')
    login = request(base, '/auth/login', {'username': 'study-reader-001', 'password': 'study-reader-demo'})
    require(request(base, '/auth/me', token=login['token'])['role'] == 'user', 'study reader login')

    users = parallel_create(lambda i: request(base, '/auth/register',
                            {'username': f'baseline-reader-{i}', 'password': 'baseline-password'}))
    require(len({u['user']['id'] for u in users}) == 20, 'duplicate user ID')
    reader = users[0]
    token = reader['token']
    request(base, '/me/reading-list', {'book_id': 1}, token)
    reader_id = reader['user']['id']
    path = f'/users/{reader_id}/reading-list'
    require([b['id'] for b in request(base, path, token=token)] == [1], 'owner list by ID')
    expect_denial(base, path, 401)
    expect_denial(base, path, 403, users[1]['token'])
    expect_denial(base, path, 403, admin)
    own_list = graphql(base, 'query($id:ID!){user(id:$id){readingList{id}}}', {'id':str(reader_id)}, token)
    require(own_list['user']['readingList'] == [{'id':'1'}], 'nested personal list')
    preflight = Request(base + '/graphql', method='OPTIONS', headers={
        'Origin': 'http://localhost:8080', 'Access-Control-Request-Method': 'POST',
        'Access-Control-Request-Headers': 'authorization,content-type',
    })
    with urlopen(preflight, timeout=10) as response:
        require(response.status == 204 and
                'authorization' in response.headers['Access-Control-Allow-Headers'].lower(), 'CORS')
    service = 'import-' + driver
    container = compose('ps', '-aq', service).strip()
    compose('start', service)
    exit_code = subprocess.check_output(['docker', 'wait', container], text=True)
    require(exit_code.strip() == '0', 'repeated import failed')
    require(check_study_dataset(base, request, graphql, ROOT / 'data/prepared') == seed,
            'repeat changed study IDs or relationships')
    require(sorted(map(normalized, request(base, '/books'))) == original, 'repeat changed catalog')
    require([b['id'] for b in request(base, '/me/reading-list', token=token)] == [1], 'repeat changed list')

    def author(i):
        name = f'Baseline author {i}'
        if i % 2:
            return graphql(base, 'mutation($a: CreateAuthorInput!) { createAuthor(input:$a){id} }',
                           {'a': {'name': name}}, admin)['createAuthor']
        return request(base, '/authors', {'name': name}, admin)

    authors = parallel_create(author)
    require(len({int(a['id']) for a in authors}) == 20, 'duplicate author ID')
    author_id = int(authors[0]['id'])

    def book(i):
        title = f'Baseline book {i}'
        if i % 2:
            return graphql(base, 'mutation($b:CreateBookInput!){createBook(input:$b){id title}}',
                           {'b': {'authorId': str(author_id), 'title': title}}, admin)['createBook']
        return request(base, '/books', {'author_id': author_id, 'title': title}, admin)

    books = parallel_create(book)
    new_ids = {int(b['id']) for b in books}
    require(len(new_ids) == 20 and new_ids.isdisjoint(b[0] for b in original), 'wrong book IDs')
    current = list(map(normalized, request(base, '/books')))
    require(len(current) == 120 and sorted(b for b in current if b[0] not in new_ids) == original,
            'concurrent writes changed original catalog')
    require({(b[0], b[1], b[3]) for b in current if b[0] in new_ids} ==
            {(int(b['id']), f'Baseline book {i}', author_id) for i, b in enumerate(books)}, 'created book content')
    nested = graphql(base, '{ authors { id books { id } } }')['authors']
    linked = next(a['books'] for a in nested if int(a['id']) == author_id)
    require({int(b['id']) for b in linked} == new_ids, 'nested author books')

    highest = max(new_ids)
    request(base, '/me/reading-list', {'book_id': highest}, token)
    request(base, f'/books/{highest}', token=admin, method='DELETE')
    require([b['id'] for b in request(base, '/me/reading-list', token=token)] == [1], 'book deletion')
    if driver == 'mongo':
        count = compose('exec','-T','mongodb','mongosh','book_catalog','--quiet',
                        '--username','book_user','--password','book_password','--authenticationDatabase','admin',
                        '--eval', f'print(db.reading_list.countDocuments({{book_id:{highest}}}))')
        require(count.strip() == '0', 'stored reading-list reference survived deletion')
    compose('restart', 'app-' + driver)
    base = ready(compose, driver)
    require(int(book(20)['id']) > highest, 'ID reused after restart')
    check_reviews(base, request, graphql, admin, reader, users[1])
    check_publishers(base, request, graphql, admin, token)
    print(f'{driver}: catalog, repeat import, 20 readers, 20 authors, 20 books, links, restart, reviews and publishers OK', flush=True)
    return original, admin


def check_both(compose):
    with (ROOT / 'data/prepared/books.csv').open(encoding='utf-8-sig', newline='') as file:
        source = Counter((r['title'],r['author'],r['description']) for r in csv.DictReader(file))
    pg, pg_token = check(compose, 'postgres', source)
    mongo, mongo_token = check(compose, 'mongo', source)
    require(pg == mongo, 'initial catalogs differ, including IDs')
    expect_denial(ready(compose, 'mongo'), '/auth/me', 401, pg_token)
    expect_denial(ready(compose, 'postgres'), '/auth/me', 401, mongo_token)
    print('Four configurations passed.', flush=True)


def main():
    project = 'book-baseline-' + uuid.uuid4().hex[:12]
    command = ['docker','compose','-p',project,'-f',str(ROOT / 'docker-compose.yml'),
               '-f',str(ROOT / 'tests/compose.baseline.yaml')]

    def compose(*args):
        return subprocess.check_output(command + list(args), cwd=ROOT, text=True)

    print('Isolated project:', project, flush=True)
    try:
        compose('up','--build','-d')
        check_both(compose)
    finally:
        compose('down','--volumes')


if __name__ == '__main__':
    main()
