"""Publisher administration checks on a disposable catalog."""
from urllib.error import HTTPError


def check_publishers(base, request, graphql, admin, reader):
    author_id = request(base, '/authors')[0]['id']
    books = [request(base, '/books', {'title': f'Publisher fixture {i}', 'author_id': author_id},
                     admin)['id'] for i in range(2)]
    create = 'mutation($name:String!){createPublisher(name:$name){id name}}'
    update = 'mutation($id:ID!,$name:String!){updatePublisher(id:$id,name:$name){id name}}'
    delete = 'mutation($id:ID!){deletePublisher(id:$id)}'
    set_book = 'mutation($book:ID!,$id:ID!){setBookPublisher(bookId:$book,publisherId:$id)}'
    clear = 'mutation($book:ID!){clearBookPublisher(bookId:$book)}'

    def rest_error(status, path, body, token, method):
        try:
            request(base, path, body, token, method)
        except HTTPError as e:
            assert e.code == status, (path, e.code)
        else:
            raise AssertionError((path, 'expected', status))

    def gql_error(query, variables, token, message):
        result = request(base, '/graphql', {'query': query, 'variables': variables}, token)
        assert any(e['message'] == message for e in result.get('errors', [])), result

    for api in ('rest', 'graphql'):
        name = 'Fixture Press'
        publisher = (request(base, '/publishers', {'name': name}, admin) if api == 'rest'
                     else graphql(base, create, {'name': name}, admin)['createPublisher'])
        pid = int(publisher['id'])
        path = f'/publishers/{pid}'
        args = {'id': str(pid)}
        book_args = {'book': str(books[0])}
        link = f'/books/{books[0]}/publisher'
        operations = [
            ('POST', '/publishers', {'name': name}, create, {'name': name}),
            ('PUT', path, {'name': name}, update, dict(args, name=name)),
            ('DELETE', path, None, delete, args),
            ('PUT', link, {'publisher_id': pid}, set_book, dict(book_args, **args)),
            ('DELETE', link, None, clear, book_args),
        ]
        for method, url, body, query, variables in operations:
            for token, status, message in [(None, 401, 'authentication required'),
                                           (reader, 403, 'admin access required')]:
                rest_error(status, url, body, token, method)
                gql_error(query, variables, token, message)
        name = 'Updated Press'
        if api == 'rest':
            request(base, path, {'name': name}, admin, 'PUT')
        else:
            graphql(base, update, dict(args, name=name), admin)
        assert request(base, path) == {'id': pid, 'name': name}
        rest_error(400, path, {'name': '  '}, admin, 'PUT')
        gql_error(update, dict(args, name='  '), admin, 'publisher name is required')
        rest_error(400, link, {}, admin, 'PUT')
        rest_error(400, link, {'publisher_id': 999999999}, admin, 'PUT')
        gql_error(set_book, dict(book_args, id='999999999'), admin, 'invalid reference')
        for book in books:
            if api == 'rest':
                request(base, f'/books/{book}/publisher', {'publisher_id': pid}, admin, 'PUT')
            else:
                graphql(base, set_book, dict(args, book=str(book)), admin)
            assert request(base, f'/books/{book}')['publisher_id'] == pid
            result = graphql(base, 'query($id:ID!){book(id:$id){publisher{id name}}}', {'id': str(book)})
            assert result['book']['publisher'] == {'id': str(pid), 'name': name}
        for book in books:
            rest_error(409, path, None, admin, 'DELETE')
            gql_error(delete, args, admin, 'conflict')
            if api == 'rest':
                request(base, f'/books/{book}/publisher', token=admin, method='DELETE')
            else:
                graphql(base, clear, {'book': str(book)}, admin)
            assert request(base, f'/books/{book}').get('publisher_id') is None
        if api == 'rest':
            request(base, path, token=admin, method='DELETE')
        else:
            graphql(base, delete, args, admin)
        rest_error(404, path, None, None, 'GET')
    for book in books:
        request(base, f'/books/{book}', token=admin, method='DELETE')
