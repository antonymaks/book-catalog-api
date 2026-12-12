"""Review acceptance checks for the disposable baseline catalog."""
from concurrent.futures import ThreadPoolExecutor
from urllib.error import HTTPError


def check_reviews(base, request, graphql, admin, reader, other):
    uid, token = reader['user']['id'], reader['token']
    author = request(base, '/authors')[0]
    book = request(base, '/books', {'author_id': author['id'], 'title': 'Review fixture',
                                    'description': 'Review contract'}, admin)
    bid = book['id']
    content = {'rating': 4, 'text': 'First impression'}
    body = dict(content, book_id=bid)
    create = 'mutation($i:CreateReviewInput!){createReview(input:$i){id userId bookId rating text}}'
    update = 'mutation($id:ID!,$i:UpdateReviewInput!){updateReview(id:$id,input:$i){rating text}}'
    delete = 'mutation($id:ID!){deleteReview(id:$id)}'
    gql_body = dict(content, bookId=str(bid))

    def http_error(code, path, body=None, jwt=None, method=None):
        try:
            request(base, path, body, jwt, method)
        except HTTPError as err:
            assert err.code == code, (err.code, path)
        else:
            raise AssertionError((path, 'expected', code))

    def gql_error(query, variables, jwt, message):
        result = request(base, '/graphql', {'query': query, 'variables': variables}, jwt)
        assert any(e['message'] == message for e in result.get('errors', [])), result

    assert request(base, f'/reviews?book_id={bid}') == []
    http_error(401, '/reviews', body)
    http_error(400, '/reviews', dict(body, user_id=other['user']['id']), token)
    gql_error(create, {'i': gql_body}, None, 'authentication required')
    for bad in ({'rating': 0}, {'rating': 6}, {'text': ' \t'}):
        http_error(400, '/reviews', dict(body, **bad), token)
        gql_error(create, {'i': dict(gql_body, **bad)}, token,
                  'rating must be 1 to 5 and text must be nonblank')
    http_error(400, '/reviews', dict(body, book_id=999999999), token)

    def attempt(_):
        try:
            return request(base, '/reviews', body, token)
        except HTTPError as err:
            assert err.code == 409, err
            return None

    with ThreadPoolExecutor(max_workers=4) as pool:
        created = [r for r in pool.map(attempt, range(4)) if r]
    assert len(created) == 1, created
    review = created[0]
    rid = review['id']
    path = f'/reviews/{rid}'
    args = {'id': str(rid)}
    assert review == dict(body, id=rid, user_id=uid)
    assert request(base, path) == review
    assert request(base, f'/reviews?user_id={uid}&book_id={bid}') == [review]
    assert request(base, f'/reviews?user_id={other["user"]["id"]}&book_id={bid}') == []
    gql_error(create, {'i': gql_body}, token, 'conflict')
    http_error(409, f'/books/{bid}', jwt=admin, method='DELETE')
    gql_error('mutation($id:ID!){deleteBook(id:$id)}', {'id': str(bid)}, admin, 'conflict')
    for jwt in (other['token'], admin):
        http_error(403, path, content, jwt, 'PUT')
        gql_error(update, dict(args, i=content), jwt, 'forbidden')
    http_error(403, path, jwt=other['token'], method='DELETE')
    gql_error(delete, args, other['token'], 'forbidden')
    http_error(400, path, dict(content, text='   '), token, 'PUT')
    gql_error(update, dict(args, i=dict(content, rating=9)), token,
              'rating must be 1 to 5 and text must be nonblank')
    changed = {'rating': 5, 'text': 'Second impression'}
    assert graphql(base, update, dict(args, i=changed), token)['updateReview'] == changed
    updated = request(base, path, content, token, 'PUT')
    assert updated == review
    nested = graphql(base, '''query($u:ID!,$b:ID!,$r:ID!){
        user(id:$u){ reviews {book {id author{id} publisher{id}}} }
        book(id:$b){ reviews {user{id}} }
        review(id:$r){rating text}
    }''', {'u': str(uid), 'b': str(bid), 'r': str(rid)})
    assert nested['user']['reviews'] == [{'book': {'id': str(bid), 'author': {'id': str(author['id'])},
                                                   'publisher': None}}], nested
    assert nested['book']['reviews'] == [{'user': {'id': str(uid)}}]
    assert nested['review'] == content
    request(base, path, token=token, method='DELETE')
    http_error(404, path)
    assert graphql(base, 'query($id:ID!){review(id:$id){id}}', args)['review'] is None
    again = graphql(base, create, {'i': gql_body}, token)['createReview']
    assert again['userId'] == str(uid) and again['bookId'] == str(bid)
    assert graphql(base, delete, {'id': again['id']}, admin)['deleteReview'] is True
    another = request(base, '/reviews', body, other['token'])
    assert another['user_id'] == other['user']['id']
    request(base, f'/reviews/{another["id"]}', token=admin, method='DELETE')
    assert request(base, f'/reviews?book_id={bid}') == []
    request(base, f'/books/{bid}', token=admin, method='DELETE')
